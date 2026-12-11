package main

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/assurrussa/gouploads/host"
	"github.com/google/uuid"
	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
)

const (
	uploadLivePattern = "flint-upload.{actor}"
	uploadLivePrefix  = "flint-upload."
	uploadLiveEvent   = "UploadUpdated"
)

type uploadRealtime struct {
	panel   *flint.Panel
	gateway bootstrap.RealtimeGateway
}

func (p *uploadRealtime) wire(opts *laravel.Options, panel *flint.Panel) {
	p.panel = panel
	p.gateway.Wire(opts, realtime.Config{
		Panel: panel, MaxRevocationDelay: 55 * time.Second,
		Identity: p.identity, ReadSession: p.readSession, Channel: uploadChannelAccess,
	}, uploadLivePattern, true)
}

func (p *uploadRealtime) close(ctx context.Context) error { return p.gateway.Close(ctx) }

func (p *uploadRealtime) identity(r *web.Request) (realtime.Identity, error) {
	current, err := p.panel.IndependentRealtimeIdentity(r)
	return realtime.Identity{Principal: current.Principal, SessionRef: current.SessionRef}, err
}

func (p *uploadRealtime) readSession(ctx context.Context, ref string) (realtime.Session, error) {
	current, err := p.panel.ReadIndependentRealtimeSession(ctx, ref)
	// The panel snapshot may be older; the session is always read from the
	// writer. Cap the socket lease separately so logout takes effect quickly.
	deadline := current.ObservedAt.Add(5 * time.Second)
	return realtime.Session{
		Principal: current.Principal, ObservedAt: current.ObservedAt, ExpiresAt: minTime(current.ExpiresAt, deadline),
	}, err
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (p *uploadRealtime) authURL() string {
	return p.panel.URL("/broadcasting/auth")
}

func uploadChannelAccess(_ context.Context, name string) (realtime.ChannelAccess, error) {
	raw, ok := strings.CutPrefix(name, "private-"+uploadLivePrefix)
	id, err := uuid.Parse(raw)
	if !ok || err != nil || id == uuid.Nil || id.String() != raw {
		return realtime.ChannelAccess{}, resource.ErrForbidden
	}
	return realtime.ChannelAccess{
		Permission: bootstrap.UploadLivePermission,
		CheckEvent: true,
		MatchPrincipal: func(principal flint.Principal) bool {
			actor, err := uploadActor(principal, nil)
			return err == nil && actor.UserUUID.String() == raw
		},
	}, nil
}

// Publish deliberately discards the domain event body. The UI can only use
// this signal to read its existing actor- and slot-bound upload receipt again.
func (p *uploadRealtime) Publish(ctx context.Context, actor host.UserID, event host.Event) error {
	if actor.IsZero() || event == nil || event.EventName() != "files.upload.status" {
		return nil
	}
	return p.wake(ctx, actor)
}

func (p *uploadRealtime) wake(ctx context.Context, actor host.UserID) error {
	if p == nil || actor.IsZero() {
		return nil
	}
	return p.gateway.Publish(ctx, broadcast.Private(uploadLivePrefix+actor.String()), uploadLiveEvent)
}

func (p *uploadRealtime) liveIntent(ctx context.Context, actor host.UserID) *resource.TusLive {
	client := view.VendorAsset(ctx, "starter", "upload-live.js")
	if origin := p.gateway.ExternalOrigin(); origin != "" {
		separator := "?"
		if strings.Contains(client, "?") {
			separator = "&"
		}
		client += separator + "gateway=" + url.QueryEscape(origin)
	}
	return &resource.TusLive{
		Key: p.gateway.Key(), Channel: uploadLivePrefix + actor.String(), AuthURL: p.authURL(),
		ClientURL: client,
	}
}

func uploadActor(p flint.Principal, metadata map[string]string) (host.UploadContext, error) {
	id, err := strconv.ParseInt(p.Subject, 10, 64)
	if p.Namespace != "flint-admin" || err != nil || id <= 0 || strconv.FormatInt(id, 10) != p.Subject {
		return host.UploadContext{}, resource.ErrForbidden
	}
	actor := uuid.NewSHA1(uuid.NameSpaceURL, []byte("flint-starter/admin/"+p.Subject))
	return host.UploadContext{UserID: id, UserUUID: host.UserID(actor), Metadata: metadata}, nil
}

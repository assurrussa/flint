package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	gologger "github.com/assurrussa/gologger"
	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	sendresizefile "github.com/assurrussa/gouploads/domain/files/usecases/command/send_resize_file"
	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/resource"
)

// The full example is original-only unless the operator provides a processor
// and opts specific Resource fields in. Hosts can use their own preset.
func configuredVideoProcessing(env *config.Env) (*videoProcessing, error) {
	if !env.Bool("FLINT_VIDEO_PROCESSING", false) {
		return nil, env.Err()
	}
	endpoint := strings.TrimSpace(env.Require("FLINT_VIDEO_RESIZER_URL"))
	token := strings.TrimSpace(env.Require("FLINT_VIDEO_RESIZER_TOKEN"))
	namespace := strings.TrimSpace(env.Require("FLINT_VIDEO_PROCESSING_NAMESPACE"))
	fields := env.List("FLINT_VIDEO_PROCESSING_FIELDS")
	maximum := env.Int("FLINT_VIDEO_PROCESSING_MAX_BYTES", videoLimit)
	width := env.Int("FLINT_VIDEO_PROCESSING_WIDTH", 1280)
	height := env.Int("FLINT_VIDEO_PROCESSING_HEIGHT", 720)
	if err := env.Err(); err != nil {
		return nil, err
	}
	u, err := url.Parse(endpoint)
	if err != nil || !trustedProcessor(u) || token == "" || namespace == "" || width <= 0 || height <= 0 {
		return nil, errors.New("invalid starter video processor endpoint, token, namespace, or dimensions")
	}
	targets := make(map[host.ObjectType]struct{}, len(fields))
	for _, field := range fields {
		res, key, found := strings.Cut(field, ".")
		if !found || res == "" || key == "" || strings.Contains(key, ".") {
			return nil, fmt.Errorf("invalid starter processing field %q (want resource.field)", field)
		}
		targets[slotType(resource.UploadTarget{Resource: res, Field: key})] = struct{}{}
	}
	api := &http.Client{Timeout: 15 * time.Second, CheckRedirect: rejectResizeRedirect}
	artifacts := &http.Client{
		Timeout: 90 * time.Second, CheckRedirect: rejectResizeRedirect, Transport: resizeArtifactTransport{},
	}
	client, err := clientresizer.New(clientresizer.NewOptions(api, endpoint, endpoint, gologger.Discard(),
		clientresizer.WithVideoResizerToken(token), clientresizer.WithArtifactClient(artifacts)))
	if err != nil {
		return nil, errors.New("cannot configure starter Media Resizer client")
	}
	processing := &videoProcessing{
		namespace: namespace, slots: targets, endpoint: endpoint, client: client, maximumBytes: int64(maximum), window: time.Hour,
		profile: sendresizefile.Preset{Name: "compressed", Format: "mp4", Width: width, Height: height, Quality: 82},
	}
	_, err = processing.strategy()
	return processing, err
}

func trustedProcessor(u *url.URL) bool {
	if u == nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" ||
		u.ForceQuery || u.Fragment != "" || u.Opaque != "" || u.Path == "" || u.Path == "/" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme != "http" {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return host != "" && (!strings.Contains(host, ".") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".localhost"))
}

func rejectResizeRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

const resizeArtifactIdle = 15 * time.Second

// Bound time without transfer progress as well as total download time. A slow
// but active body must not share the job API's short request deadline.
type resizeArtifactTransport struct{}

func (resizeArtifactTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(req.Context())
	timer := time.AfterFunc(resizeArtifactIdle, func() { cancel(context.DeadlineExceeded) })
	closeStream := func() {
		timer.Stop()
		cancel(nil)
	}
	resp, err := http.DefaultTransport.RoundTrip(req.WithContext(ctx))
	if err != nil {
		closeStream()
		return nil, err
	}
	timer.Reset(resizeArtifactIdle)
	resp.Body = &resizeArtifactBody{ReadCloser: resp.Body, idle: timer, stop: closeStream}
	return resp, nil
}

type resizeArtifactBody struct {
	io.ReadCloser
	idle *time.Timer
	stop func()
}

func (b *resizeArtifactBody) Read(buf []byte) (int, error) {
	n, err := b.ReadCloser.Read(buf)
	if n > 0 && err == nil {
		b.idle.Reset(resizeArtifactIdle)
	}
	return n, err
}

func (b *resizeArtifactBody) Close() error {
	b.stop()
	return b.ReadCloser.Close()
}

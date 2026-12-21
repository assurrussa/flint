package analytics

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"golang.org/x/oauth2"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const (
	connectionsPath = path + "/connections"
	callbackPath    = connectionsPath + "/callback"
	startPath       = connectionsPath + "/start"
	selectPath      = connectionsPath + "/select"
	cancelPath      = connectionsPath + "/cancel"
	disconnectPath  = connectionsPath + "/disconnect"
	revokePath      = connectionsPath + "/revoke"
	pickParam       = "selection"
	notAvailable    = "unavailable"
)

type connectionScreen struct {
	Callback   string           `json:"callback"`
	Property   string           `json:"property,omitempty"`
	Start      string           `json:"start"`
	Disconnect string           `json:"disconnect,omitempty"`
	Revoke     string           `json:"revoke,omitempty"`
	Choose     string           `json:"choose,omitempty"`
	Cancel     string           `json:"cancel,omitempty"`
	Options    []propertyOption `json:"options,omitempty"`
	Notice     string           `json:"notice,omitempty"`
}

func (s *service) connectionRoutes() []flint.Route {
	return []flint.Route{
		flint.Get(connectionsPath, s.connections).Renders(page).Policy(s.canManage).WithNavigation(flint.Navigation{
			ID: moduleID + ".connections", Title: "Analytics connections",
			Titles: map[string]string{"ru": "Подключения аналитики"}, Icon: "settings",
		}),
		flint.Post(startPath, s.start).Policy(s.canManage),
		flint.Get(callbackPath, s.callback),
		flint.Post(selectPath, s.choose).Policy(s.canManage),
		flint.Post(cancelPath, s.cancel).Policy(s.canManage),
		flint.Post(disconnectPath, s.disconnect(false)).Policy(s.canManage),
		flint.Post(revokePath, s.disconnect(true)).Policy(s.canManage),
	}
}

func (s *service) canManage(r *web.Request) error {
	for _, b := range s.sites {
		if s.permitted(r, b, true) {
			return nil
		}
	}
	return resource.ErrForbidden
}

func (s *service) connections(r *web.Request) *web.Response {
	b, ok := s.selectBinding(r, true)
	if !ok || actor(r) == "" {
		return web.Abort(http.StatusForbidden)
	}
	row, err := b.state(r.Context())
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	c := &connectionScreen{Callback: s.callbackURL(r), Start: b.link(r, startPath, 0)}
	if row.ScopeKey == b.configuration && row.Property != "" && !row.Revoked {
		c.Property = row.Property
		revision := "&revision=" + url.QueryEscape(digest(row.Generation))
		c.Disconnect = b.link(r, disconnectPath, 0) + revision
		c.Revoke = b.link(r, revokePath, 0) + revision
	}
	if row.ScopeKey == b.configuration && row.Revoked {
		c.Notice = "revoked"
	}
	switch notice := r.URL.Query().Get("notice"); notice {
	case "denied", notAvailable, "unconfirmed", "missing":
		c.Notice = notice
	}
	if ref := r.URL.Query().Get(pickParam); ref != "" {
		a, exists := readAttempt(r, ref, false)
		if !exists || !a.matches(b) || a.Prior != row.Generation || a.Token == nil {
			return web.Abort(http.StatusForbidden)
		}
		suffix := "&" + pickParam + "=" + url.QueryEscape(ref)
		c.Choose, c.Cancel = b.link(r, selectPath, 0)+suffix, b.link(r, cancelPath, 0)+suffix
		c.Options = a.Options
	}
	q := b.period(date.Now(r.Context()), week)
	view := screen{Site: b.name, Zone: q.TimeZone, Start: q.Start, End: q.End, Status: "pending", Periods: []choice{}, Connection: c}
	s.targets(r, b, &view, true)
	return inertia.Render(page, inertia.Props{"analytics": view})
}

func (s *service) action(r *web.Request) (binding, bool) {
	q := r.URL.Query()
	if len(q["site"]) != 1 || len(q["source"]) != 1 || actor(r) == "" {
		return binding{}, false
	}
	return s.selectBinding(r, true)
}

func (s *service) start(r *web.Request) *web.Response {
	b, ok := s.action(r)
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	row, err := b.state(r.Context())
	if err != nil || pruneAttempts(r) != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	a := attempt{
		Key: b.key(), Actor: actor(r), Config: b.configuration, Prior: row.Generation,
		Verifier: oauth2.GenerateVerifier(), Redirect: s.callbackURL(r),
	}
	state, err := a.save(r)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	cfg := b.oauthConfig(a.Redirect)
	return redirect(cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"),
		oauth2.S256ChallengeOption(a.Verifier)))
}

func redirect(location string) *web.Response {
	res := web.Redirect(location)
	res.Header.Set("Referrer-Policy", "no-referrer")
	res.Header.Set("Cache-Control", "no-store")
	return res
}

func (b binding) result(r *web.Request, notice string) *web.Response {
	location := b.link(r, connectionsPath, 0)
	if notice != "" {
		location += "&notice=" + url.QueryEscape(notice)
	}
	return redirect(location)
}

func (s *service) callback(r *web.Request) *web.Response {
	q := r.URL.Query()
	if len(q["state"]) != 1 {
		return web.Abort(http.StatusForbidden)
	}
	a, ok := readAttempt(r, q.Get("state"), true)
	if !ok || a.Verifier == "" || a.Redirect != s.callbackURL(r) {
		return web.Abort(http.StatusForbidden)
	}
	for _, b := range s.sites {
		if !a.matches(b) || !s.permitted(r, b, true) {
			continue
		}
		if q.Has("error") {
			return b.result(r, "denied")
		}
		if len(q["code"]) != 1 || q.Get("code") == "" || len(q.Get("code")) > 4096 {
			return web.Abort(http.StatusBadRequest)
		}
		return s.exchange(r, b, a, q.Get("code"))
	}
	return web.Abort(http.StatusForbidden)
}

func (s *service) exchange(r *web.Request, b binding, a attempt, code string) *web.Response {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	cfg := b.oauthConfig(a.Redirect)
	token, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(a.Verifier))
	if err != nil || !token.Valid() || token.RefreshToken == "" {
		return b.result(r, notAvailable)
	}
	if scopes, ok := token.Extra("scope").(string); ok && !strings.Contains(" "+scopes+" ", " "+cfg.Scopes[0]+" ") {
		return b.result(r, notAvailable)
	}
	properties, err := b.options(ctx, token)
	if err != nil {
		return b.result(r, notAvailable)
	}
	if len(properties) == 0 {
		return b.result(r, "missing")
	}
	if !s.permitted(r, b, true) {
		return web.Abort(http.StatusForbidden)
	}
	a.Verifier, a.Token, a.Options = "", token, properties
	key, err := a.save(ctx)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	return redirect(b.link(r, connectionsPath, 0) + "&" + pickParam + "=" + url.QueryEscape(key))
}

func (s *service) choose(r *web.Request) *web.Response {
	b, ok := s.action(r)
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	a, ok := readAttempt(r, r.URL.Query().Get(pickParam), true)
	property := r.PostFormValue(propertyColumn)
	if !ok || !a.matches(b) || a.Token == nil || !a.allows(property) {
		return web.Abort(http.StatusForbidden)
	}
	if err := b.connect(r, a.Prior, property, a.Token); err != nil {
		return web.Abort(http.StatusConflict)
	}
	if s.view(r, b.id) {
		return redirect(b.link(r, path, week))
	}
	return b.result(r, "")
}

func (s *service) cancel(r *web.Request) *web.Response {
	b, ok := s.action(r)
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	a, ok := readAttempt(r, r.URL.Query().Get(pickParam), true)
	if !ok || !a.matches(b) || a.Token == nil {
		return web.Abort(http.StatusForbidden)
	}
	return b.result(r, "denied")
}

func (s *service) disconnect(remote bool) web.Handler {
	return func(r *web.Request) *web.Response {
		b, ok := s.action(r)
		if !ok {
			return web.Abort(http.StatusForbidden)
		}
		resolved, active, err := b.resolve(r)
		if err != nil || !active || digest(resolved.generation) != r.URL.Query().Get("revision") {
			return web.Abort(http.StatusConflict)
		}
		row, err := resolved.currentGrant(r).First[grantRow](r)
		if err != nil {
			return web.Abort(http.StatusConflict)
		}
		n, err := resolved.currentGrant(r).Update(r, invalidate(false))
		if err != nil || n != 1 {
			return web.Abort(http.StatusConflict)
		}
		if remote {
			token, err := resolved.decode(r, row.EncryptedToken)
			if err != nil || !revoke(r, token.RefreshToken) {
				return b.result(r, "unconfirmed")
			}
		}
		return b.result(r, "")
	}
}

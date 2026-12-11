package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/broadcast"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/realtime"
)

// External mode uses the existing GoWebSockets protected gateway protocol.
// The browser and Laravel publisher use Laravel's Reverb connection URL, while
// protected authorization and binding use separate private credentials.
type externalUploadGateway struct {
	publicOrigin  string
	authorizePath string
	authorize     http.Handler
	control       *realtime.ControlClient
}

func newExternalUploadGateway(
	env *config.Env, connection config.BroadcastConnection, appOrigin string, module *realtime.Module,
) (*externalUploadGateway, error) {
	origin, err := externalUploadOrigin(connection.URL, appOrigin)
	if err != nil {
		return nil, err
	}
	controlToken := env.String("FLINT_UPLOAD_REALTIME_CONTROL_TOKEN", "")
	authToken := env.String("FLINT_UPLOAD_REALTIME_AUTH_TOKEN", "")
	if controlToken == authToken || controlToken == connection.Secret || authToken == connection.Secret ||
		controlToken == connection.Key || authToken == connection.Key {
		return nil, errors.New("starter external upload realtime requires separate app, authorization and control credentials")
	}
	control, err := realtime.NewControlClient(env.String("FLINT_UPLOAD_REALTIME_CONTROL_URL", ""), connection.AppID, controlToken)
	if err != nil {
		return nil, err
	}
	authorize, err := module.AuthorizationHandler(authToken)
	if err != nil {
		return nil, err
	}
	return &externalUploadGateway{
		publicOrigin: origin, authorizePath: realtime.ControlPrefix + connection.AppID + "/authorize",
		authorize: authorize, control: control,
	}, nil
}

func externalUploadOrigin(value, appOrigin string) (string, error) {
	origin, err := bootstrap.RealtimeBrowserOrigin(value)
	if err != nil {
		return "", errors.New("starter external upload realtime requires a valid Laravel Reverb origin")
	}
	if strings.HasPrefix(origin, "https://") {
		return origin, nil
	}
	u, err := url.Parse(origin)
	if err != nil {
		return "", err
	}
	host := u.Hostname()
	if strings.HasPrefix(appOrigin, "https://") || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
		return "", errors.New("starter external upload realtime requires HTTPS except on local HTTP loopback")
	}
	return origin, nil
}

func publishExternalUploadHint(ctx context.Context, channel string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return broadcast.SendNow(ctx, broadcast.Private(channel), uploadLiveEvent, struct{}{})
}

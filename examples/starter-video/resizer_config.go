package main

import (
	"errors"
	"fmt"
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
	httpClient := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	client, err := clientresizer.New(clientresizer.NewOptions(httpClient, endpoint, endpoint, gologger.Discard(),
		clientresizer.WithVideoResizerToken(token), clientresizer.WithArtifactClient(httpClient)))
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

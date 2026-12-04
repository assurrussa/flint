package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"time"
	"unicode"

	laravel "go.laravel.com"
)

const dokployProxy = "dokploy-traefik"

func configureTrustedProxies(m *laravel.Middleware, configured string) {
	if strings.TrimSpace(configured) == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var err error
	m.Proxies, err = trustedProxyAddresses(ctx, configured, net.DefaultResolver.LookupNetIP)
	if err != nil {
		slog.Warn("Could not discover the Dokploy proxy. Set TRUSTED_PROXIES to the proxy IP or CIDR.",
			"proxy", dokployProxy, "error", err)
		return
	}
	if strings.TrimSpace(configured) == dokployProxy {
		slog.Info("Trusting the detected Dokploy proxy", "proxy", m.Proxies[0])
	}
}

func trustedProxyAddresses(
	ctx context.Context, configured string, lookup func(context.Context, string, string) ([]netip.Addr, error),
) ([]string, error) {
	proxies := strings.FieldsFunc(configured, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	if len(proxies) != 1 || proxies[0] != dokployProxy {
		return proxies, nil
	}

	addresses, err := lookup(ctx, "ip", dokployProxy)
	if err != nil {
		return nil, err
	}
	// The standard Dokploy installation has one Traefik container on the
	// shared network. Treat ambiguous aliases as requiring explicit setup.
	var peer netip.Addr
	for _, address := range addresses {
		address = address.Unmap()
		if !address.IsPrivate() || (peer.IsValid() && address != peer) {
			return nil, errors.New("the Dokploy proxy must resolve to a single private IP")
		}
		peer = address
	}
	if !peer.IsValid() {
		return nil, errors.New("no IP address found for the Dokploy proxy")
	}
	return []string{peer.String()}, nil
}

package bootstrap //nolint:testpackage // The proxy resolver is an internal starter detail.

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"testing"
)

func TestTrustedProxyAddresses(t *testing.T) {
	const proxyIP = "172.24.0.5"
	tests := []struct {
		name       string
		configured string
		resolved   []string
		lookupErr  error
		want       []string
		wantLookup bool
		wantErr    bool
	}{
		{name: "unconfigured", configured: " "},
		{name: "manual", configured: "172.24.0.40,\t10.10.1.0/24", want: []string{"172.24.0.40", "10.10.1.0/24"}},
		{
			name: "docker", configured: dokployProxy, resolved: []string{proxyIP, proxyIP},
			want: []string{proxyIP}, wantLookup: true,
		},
		{
			name: "private IPv6", configured: dokployProxy, resolved: []string{"fd00::5"},
			want: []string{"fd00::5"}, wantLookup: true,
		},
		{name: "lookup error", configured: dokployProxy, lookupErr: errors.New("missing DNS record"), wantLookup: true, wantErr: true},
		{name: "empty DNS reply", configured: dokployProxy, wantLookup: true, wantErr: true},
		{name: "public address", configured: dokployProxy, resolved: []string{"203.0.113.9"}, wantLookup: true, wantErr: true},
		{name: "ambiguous alias", configured: dokployProxy, resolved: []string{proxyIP, "172.24.0.6"}, wantLookup: true, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			lookedUp := false
			got, err := trustedProxyAddresses(t.Context(), test.configured, func(
				_ context.Context, network, host string,
			) ([]netip.Addr, error) {
				lookedUp = true
				if network != "ip" || host != dokployProxy {
					t.Fatalf("unexpected lookup %q %q", network, host)
				}
				addresses := make([]netip.Addr, 0, len(test.resolved))
				for _, address := range test.resolved {
					addresses = append(addresses, netip.MustParseAddr(address))
				}
				return addresses, test.lookupErr
			})
			if (err != nil) != test.wantErr || lookedUp != test.wantLookup || !slices.Equal(got, test.want) {
				t.Fatalf("proxies %v, lookup %t, error %v, want %v/%t/%t",
					got, lookedUp, err, test.want, test.wantLookup, test.wantErr)
			}
		})
	}
}

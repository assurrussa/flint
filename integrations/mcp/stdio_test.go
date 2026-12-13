//nolint:testpackage // Exercise the transport installed by the command.
package flintmcp

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestStdioFrameLimit(t *testing.T) {
	const small = `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	const prefix = `{"jsonrpc":"2.0","id":2,"method":"ping","params":{"x":"`
	const suffix = `"}}`
	frame := prefix + strings.Repeat("x", maxInput-len(prefix)-len(suffix)) + suffix
	large := prefix + "x" + frame[len(prefix):]
	for _, tc := range []struct {
		name, input string
		accepted    int
		wantEOF     bool
	}{
		{"exact", small + "\n" + frame + "\n" + frame + "\r\n" + small, 4, true},
		{"oversize first", large + "\n", 0, false},
		{"oversize second", small + "\n" + large + "\n", 1, false},
		{"oversize at EOF", small + "\r\n" + large, 1, false},
		{"split object", small[:1] + "\n" + small[1:] + "\n", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := io.NopCloser(strings.NewReader(tc.input))
			transport := stdioTransport(src, io.Discard)
			conn, err := transport.Connect(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = conn.Close() })
			for i := range tc.accepted {
				if _, err := conn.Read(t.Context()); err != nil {
					t.Fatalf("valid message %d rejected: %v", i+1, err)
				}
			}
			if _, err := conn.Read(t.Context()); err == nil || errors.Is(err, io.EOF) != tc.wantEOF {
				t.Fatalf("after %d messages got %v, expected EOF=%v", tc.accepted, err, tc.wantEOF)
			}
		})
	}
}

package bootstrap //nolint:testpackage // The command selector is an internal starter detail.

import "testing"

func TestServesHTTPKeepsLaravelCommandSelection(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{name: "default", want: true},
		{name: "explicit", args: []string{"serve", "--port=8080"}, want: true},
		{name: "implicit", args: []string{"--port", "8080"}, want: true},
		{name: "verbosity", args: []string{"--verbose=2", "serve"}, want: true},
		{name: "migration", args: []string{"-vv", "migrate", "--force"}},
		{name: "password command", args: []string{"flint:admin:password", "admin@example.test"}},
		{name: "help", args: []string{"serve", "-help"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := servesHTTP(test.args); got != test.want {
				t.Fatalf("servesHTTP(%q) = %v, want %v", test.args, got, test.want)
			}
		})
	}
}

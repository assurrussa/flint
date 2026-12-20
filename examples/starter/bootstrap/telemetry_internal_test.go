package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

func TestPrivateTelemetryDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	env := config.NewEnv(map[string]string{"FLINT_TELEMETRY": "extended", "FLINT_PROMETHEUS_DIR": dir})
	m, err := starterMonitor(env)
	if err != nil {
		t.Fatal(err)
	}
	var options laravel.Options
	installExporter(&options, env, m)
	if len(options.Ticks) != 1 || options.Ticks[0].When(laravel.Host{}) {
		t.Fatal("export enabled for a one-off command")
	}
	if err := exportMetrics(dir, m, false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "flint-web.prom")
	meta, err := os.Stat(file)
	if err != nil || meta.Mode().Perm()&0o077 != 0 {
		t.Fatalf("unsafe file: %v %v", meta, err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := exportMetrics(dir, m, true); err == nil {
		t.Fatal("export continued into a public directory")
	}
	if _, err := starterMonitor(env); err == nil {
		t.Fatal("accepted a public directory")
	}
	off := env.With(map[string]string{"FLINT_TELEMETRY": "off"})
	m, err = starterMonitor(off)
	if err != nil {
		t.Fatal(err)
	}
	var disabled laravel.Options
	installExporter(&disabled, off, m)
	if len(disabled.Ticks) != 0 {
		t.Fatal("off installed an exporter")
	}
}

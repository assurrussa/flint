package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/telemetry"
	"github.com/assurrussa/flint/telemetry/prometheus"
)

func starterMonitor(env *config.Env) (*telemetry.Monitor, error) {
	cfg := telemetry.Config{Connection: env.String("FLINT_TELEMETRY_CONNECTION", "")}
	switch env.String("FLINT_TELEMETRY", disabledMode) {
	case disabledMode:
		return telemetry.New(cfg), nil
	case "basic":
		cfg.Mode = telemetry.Basic
	case "extended":
		cfg.Mode = telemetry.Extended
		cfg.Imports = env.Bool("FLINT_TELEMETRY_IMPORTS", true)
	default:
		return telemetry.New(cfg), errors.New("FLINT_TELEMETRY must be off, basic or extended")
	}
	dir := env.String("FLINT_PROMETHEUS_DIR", "")
	if dir != "" && !privateDirectory(dir) {
		return telemetry.New(cfg), errors.New("FLINT_PROMETHEUS_DIR must point to an existing private directory with an absolute path")
	}
	return telemetry.New(cfg), env.Err()
}

func privateDirectory(dir string) bool {
	info, err := os.Lstat(dir)
	return filepath.IsAbs(dir) && err == nil && info.IsDir() && info.Mode().Perm()&0o077 == 0
}

func installExporter(options *laravel.Options, env *config.Env, monitor *telemetry.Monitor) {
	dir := env.String("FLINT_PROMETHEUS_DIR", "")
	if dir == "" || env.String("FLINT_TELEMETRY", disabledMode) == disabledMode {
		return
	}
	options.Ticks = append(options.Ticks, laravel.Tick{
		Name: "starter.prometheus", Every: 5 * time.Second, Immediately: true, RunOnShutdown: true,
		When: func(h laravel.Host) bool { return h.Kind == laravel.HostServer || h.Kind == laravel.HostWorker },
		Run: func(ctx context.Context) error {
			host, _ := laravel.CurrentHost(ctx)
			return exportMetrics(dir, monitor, host.IsWorker())
		},
	})
}

func exportMetrics(dir string, monitor *telemetry.Monitor, worker bool) error {
	if !privateDirectory(dir) {
		return errors.New("metrics directory is no longer private")
	}
	name := "flint-web.prom"
	if worker {
		name = "flint-worker.prom"
	}
	f, err := os.CreateTemp(dir, ".flint-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	writeErr := prometheus.Write(f, monitor, worker)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

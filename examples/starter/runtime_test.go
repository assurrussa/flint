package main

import (
	"slices"
	"testing"

	"go.laravel.com/config"

	bridge "github.com/assurrussa/flint/integrations/gouploads"
)

func TestStarterPhotoWorkerRequiresPhotoFields(t *testing.T) {
	for _, tc := range []struct {
		name      string
		overrides map[string]string
		want      bool
	}{
		{name: "catalog only", overrides: map[string]string{"FLINT_DEMO_MESSAGES": "false"}, want: true},
		{name: "posts only", overrides: map[string]string{"FLINT_DEMO_CATALOG": "false"}, want: true},
		{name: "no photos", overrides: map[string]string{"FLINT_DEMO_MESSAGES": "false", "FLINT_DEMO_PRODUCT_UPLOADS": "false"}},
		{name: "no demos", overrides: map[string]string{"FLINT_DEMO_MESSAGES": "false", "FLINT_DEMO_CATALOG": "false"}},
		{name: "access disabled", overrides: map[string]string{"FLINT_ACCESS": "false"}},
		{name: "host login", overrides: map[string]string{"FLINT_INDEPENDENT_AUTH": "false"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := config.NewEnv(map[string]string{
				"FLINT_STARTER_VIDEO": "false", "FLINT_MEDIA_RESIZER_URL": "http://127.0.0.1/jobs",
				"FLINT_MEDIA_RESIZER_TOKEN": "fixture-token",
			}).With(tc.overrides)
			runtime, err := optionalVideo(env)
			if err != nil || (runtime != nil) != tc.want {
				t.Fatalf("unexpected photo runtime: enabled=%t, err=%v", runtime != nil, err)
			}
			if runtime != nil {
				demo := runtime.options()
				if demo.PhotoProcessing == nil || demo.Profile.Resumable != nil || len(demo.Transport.Routes) != 0 {
					t.Fatal("expected a photo profile and no TUS transport")
				}
			}
		})
	}
}

func TestVideoConnectionOnlyAdjustsMySQL(t *testing.T) {
	const isolation = "SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED"
	const callerSetting = "SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ"
	for _, tc := range []struct {
		name, url, write string
		add              bool
	}{
		{name: "mysql", url: "mysql://127.0.0.1/example", add: true},
		{name: "writer", url: "mysql://replica/example", write: "mysql://writer/example", add: true},
		{name: "postgres", url: "postgres://127.0.0.1/example"},
		{name: "sqlite", url: "sqlite::memory:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := config.Connection{URL: tc.url, WriteURL: tc.write, Init: []string{callerSetting}}
			want := slices.Clone(start.Init)
			if tc.add {
				want = append(want, isolation)
			}
			var cfg config.Config
			cfg.Database.Connection = start
			bridge.ConfigureDatabase(&cfg)
			bridge.ConfigureDatabase(&cfg)
			got := cfg.Database.Connection
			if !slices.Equal(got.Init, want) {
				t.Fatalf("unexpected initializers: %v, want %v", got.Init, want)
			}
			if !slices.Equal(start.Init, []string{callerSetting}) {
				t.Fatal("shared connection settings were modified")
			}
		})
	}
}

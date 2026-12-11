package main

import (
	"slices"
	"testing"

	"go.laravel.com/config"

	bridge "github.com/assurrussa/flint/integrations/gouploads"
)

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

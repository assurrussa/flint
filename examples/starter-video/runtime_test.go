package main

import (
	"slices"
	"testing"

	"go.laravel.com/config"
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
			got := configureVideoConnection(start)
			if !slices.Equal(got.Init, want) || !slices.Equal(configureVideoConnection(got).Init, want) {
				t.Fatalf("unexpected initializers: %v, want %v", got.Init, want)
			}
			if !slices.Equal(start.Init, []string{callerSetting}) {
				t.Fatal("shared connection settings were modified")
			}
		})
	}
}

func TestVideoTarget(t *testing.T) {
	product, err := newVideo(config.NewEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if product.endpoint != "/admin/product-media/tus" || product.options().DemoMessages {
		t.Fatal("the default no longer targets products")
	}

	message, err := newVideo(config.NewEnv(map[string]string{
		"FLINT_STARTER_VIDEO_TARGET": "messages", "FLINT_BASE_PATH": "/staff",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if message.endpoint != "/staff/message-media/tus" || !message.options().DemoMessages {
		t.Fatal("the alternative target does not mount under the panel base path")
	}
	if message.target.entity == product.target.entity || message.target.actorNamespace == product.target.actorNamespace {
		t.Fatal("message uploads must not reuse product bindings")
	}
	if _, err := newVideo(config.NewEnv(map[string]string{"FLINT_STARTER_VIDEO_TARGET": "other"})); err == nil {
		t.Fatal("accepted an unknown target")
	}
}

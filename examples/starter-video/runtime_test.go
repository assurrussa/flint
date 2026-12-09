package main

import (
	"slices"
	"testing"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/resource"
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

func TestVideoTransport(t *testing.T) {
	for _, base := range []string{"/admin", "/staff"} {
		transport, err := newVideo(config.NewEnv(map[string]string{"FLINT_BASE_PATH": base}))
		if err != nil || transport.endpoint != base+"/media/tus" {
			t.Fatalf("common endpoint under %s: %v, %v", base, transport, err)
		}
	}
	product := slotType(resource.UploadTarget{Resource: "demo-products", RecordID: "1", Field: "video"})
	seller := slotType(resource.UploadTarget{Resource: "demo-sellers", RecordID: "1", Field: "clip"})
	otherField := slotType(resource.UploadTarget{Resource: "demo-products", RecordID: "1", Field: "clip"})
	if product == seller || product == otherField || seller == otherField || product.Validate() != nil {
		t.Fatal("storage binding must distinguish resources and fields even when row IDs match")
	}
}

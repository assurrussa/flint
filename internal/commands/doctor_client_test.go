package commands_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/commands"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type doctorSeller struct{ laravelmodel.Compiled }

func TestDoctorOmitsInvalidSDKLabels(t *testing.T) {
	t.Parallel()
	snapshot := commands.Snapshot(commands.DoctorConfig{Client: panelweb.React}, &panelregistry.Registry{},
		clientbundle.Bundle{Manifest: clientbundle.Manifest{
			SDKVersion:     "0.2.0\n[OK] forged",
			SDKFingerprint: strings.Repeat("x", 64),
			SlugEditor:     true,
		}}, nil)
	if snapshot.SDKVersion != "" || snapshot.SDKFingerprint != "" || !slices.Contains(snapshot.Capabilities, "slugEditor") {
		t.Fatalf("unexpected diagnostic metadata: %+v", snapshot.ClientMetadata)
	}
}

func (doctorSeller) Definition() resource.Descriptor {
	return resource.Descriptor{
		Key: "sellers",
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.Editable()),
			fields.Slug("slug", "Slug", fields.Editable(), fields.SlugFrom("name")),
		},
	}
}

func TestDoctorClientMetadata(t *testing.T) {
	t.Parallel()
	cfg := commands.DoctorConfig{Client: panelweb.Vue, CustomClient: true}
	models := map[string]laravelmodel.Compiled{"sellers": doctorSeller{}}
	bundle := clientbundle.Bundle{Manifest: clientbundle.Manifest{
		Client: cfg.Client, Contract: clientbundle.Contract, TreePicker: true,
	}}
	snapshot := func() commands.DoctorSnapshot {
		return commands.Snapshot(cfg, &panelregistry.Registry{}, bundle, models)
	}
	// The normal registration path fails before commands become available.
	// A diagnostic snapshot taken separately must explain the same problem.
	raw, err := runCommand(t, commands.DoctorCommand(snapshot()), "--json")
	if err == nil || !strings.Contains(raw, "resource sellers field slug") || !strings.Contains(raw, "slugEditor") ||
		strings.Contains(raw, "sdkFingerprint") || strings.Contains(raw, "sdkVersion") {
		t.Fatalf("unexpected legacy client diagnostics: %s (%v)", raw, err)
	}
	bundle.SlugEditor = true
	bundle.SDKVersion = "0.2.0"
	bundle.SDKFingerprint = strings.Repeat("a", 64)
	s := snapshot()
	s.GoModuleVersion = "v0.9.0"
	cmd := commands.DoctorCommand(s)
	raw, err = runCommand(t, cmd, "--json", "--strict")
	var report commands.DoctorReport
	if err != nil || json.Unmarshal([]byte(raw), &report) != nil || !report.OK {
		t.Fatalf("unexpected current client diagnostics: %s (%v)", raw, err)
	}
	info := report.Info
	if info.Contract != 9 || info.GoModuleVersion != s.GoModuleVersion || info.SDKVersion != bundle.SDKVersion ||
		info.SDKFingerprint != bundle.SDKFingerprint || !slices.Equal(info.Capabilities, []string{"slugEditor", "treePicker"}) {
		t.Fatalf("unexpected bundle metadata: %+v", info)
	}
	text, err := runCommand(t, commands.DoctorCommand(s))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{s.GoModuleVersion, bundle.SDKVersion, bundle.SDKFingerprint, "slugEditor", "treePicker"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s in text diagnostics: %s", want, text)
		}
	}
}

package laravelmodel_test

import (
	"testing"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type minimalCompiled struct {
	laravelmodel.Compiled
	def resource.Descriptor
}

func (m minimalCompiled) Definition() resource.Descriptor { return m.def }

func asCap[C any](tb testing.TB, c laravelmodel.Compiled) C {
	tb.Helper()
	v, ok := c.(C)
	if !ok {
		tb.Fatalf("%T does not implement %T", c, *new(C))
	}
	return v
}

func TestStoreImplementsAllCapabilities(t *testing.T) {
	t.Parallel()

	compiled, err := laravelmodel.Compile(resource.Definition[example]{
		Key: "examples", Title: "Examples",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			{Key: "title", Column: "display_title", Kind: resource.Text, Read: true, Update: true},
		},
	}, options())
	if err != nil {
		t.Fatalf("compile resource: %v", err)
	}

	if _, ok := compiled.(laravelmodel.Exportable); !ok {
		t.Error("compiled store must implement Exportable")
	}
	if _, ok := compiled.(laravelmodel.Importable); !ok {
		t.Error("compiled store must implement Importable")
	}
	if _, ok := compiled.(laravelmodel.Auditable); !ok {
		t.Error("compiled store must implement Auditable")
	}
	if _, ok := compiled.(laravelmodel.SectionEditable); !ok {
		t.Error("compiled store must implement SectionEditable")
	}
	if _, ok := compiled.(laravelmodel.ActionExecutable); !ok {
		t.Error("compiled store must implement ActionExecutable")
	}
	if _, ok := compiled.(laravelmodel.ReactiveResource); !ok {
		t.Error("compiled store must implement ReactiveResource")
	}
	if _, ok := compiled.(laravelmodel.ManagerHost); !ok {
		t.Error("compiled store must implement ManagerHost")
	}
	if _, ok := compiled.(laravelmodel.MediaResource); !ok {
		t.Error("compiled store must implement MediaResource")
	}
}

func TestBindersSkipCustomCompiledWithoutCapabilities(t *testing.T) {
	t.Parallel()

	custom := minimalCompiled{def: resource.Descriptor{Key: "custom", Title: "Custom"}}
	resources := map[string]laravelmodel.Compiled{"custom": custom}

	if err := laravelmodel.BindManagers(resources); err != nil {
		t.Fatalf("BindManagers rejected minimal Compiled: %v", err)
	}
	if err := laravelmodel.BindImports(resources); err != nil {
		t.Fatalf("BindImports rejected minimal Compiled: %v", err)
	}

	// Ensure minimal Compiled does not accidentally advertise optional capabilities.
	var c laravelmodel.Compiled = custom
	if _, ok := c.(laravelmodel.Exportable); ok {
		t.Error("minimal Compiled must not implement Exportable")
	}
	if _, ok := c.(laravelmodel.Importable); ok {
		t.Error("minimal Compiled must not implement Importable")
	}
	if _, ok := c.(laravelmodel.Auditable); ok {
		t.Error("minimal Compiled must not implement Auditable")
	}
	if _, ok := c.(laravelmodel.SectionEditable); ok {
		t.Error("minimal Compiled must not implement SectionEditable")
	}
	if _, ok := c.(laravelmodel.ActionExecutable); ok {
		t.Error("minimal Compiled must not implement ActionExecutable")
	}
	if _, ok := c.(laravelmodel.ReactiveResource); ok {
		t.Error("minimal Compiled must not implement ReactiveResource")
	}
	if _, ok := c.(laravelmodel.ManagerHost); ok {
		t.Error("minimal Compiled must not implement ManagerHost")
	}
	if _, ok := c.(laravelmodel.MediaResource); ok {
		t.Error("minimal Compiled must not implement MediaResource")
	}
}

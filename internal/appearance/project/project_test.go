package project_test

import (
	"context"
	"errors"
	"testing"

	"github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/resource"
)

func TestSavePreservesOmittedModesAndClearsEmptyModes(t *testing.T) {
	t.Parallel()

	initial := project.Default()
	initial.Light = &appearance.ModeTheme{Accent: "#ABCDEF"}
	initial.Dark = &appearance.ModeTheme{Accent: "#FEDCBA"}
	store := &projectStore{current: initial}
	service := project.NewService(store, allowSave)

	outcome, err := service.Save(t.Context(), appearance.Project{
		Palette: initial.Palette, Fill: initial.Fill, Revision: initial.Revision, Dark: &appearance.ModeTheme{},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := outcome.Project
	if !outcome.Changed || got.Revision != "2" || got.Light == nil || got.Light.Accent != "#ABCDEF" || got.Dark != nil {
		t.Fatalf("saved %+v, want revision 2 with only the light overrides", outcome)
	}

	same, err := service.Save(t.Context(), got)
	if err != nil || same.Changed || same.Project.Revision != "2" || store.writes != 1 {
		t.Fatalf("unchanged save = %+v, %v, writes = %d", same, err, store.writes)
	}
}

func TestSaveNormalizesBackgroundIntensityPerMode(t *testing.T) {
	t.Parallel()

	store := &projectStore{current: project.Default()}
	service := project.NewService(store, allowSave)
	input := store.current
	light := &appearance.Background{Fill: "solid", Start: "#abcdef", Intensity: new(0)}
	dark := &appearance.Background{Fill: "gradient", Start: "#010203", End: "#010204", Intensity: new(100)}
	input.Light = &appearance.ModeTheme{Background: light}
	input.Dark = &appearance.ModeTheme{Background: dark}
	result, err := service.Save(t.Context(), input)
	if err != nil || !result.Changed {
		t.Fatalf("save backgrounds = %+v, %v", result, err)
	}
	*light.Intensity, *dark.Intensity = 25, 75
	saved := result.Project
	if v := saved.Light.Background.Intensity; v == nil || *v != 0 {
		t.Fatalf("light intensity = %v, want an independent zero", v)
	}
	if v := saved.Dark.Background.Intensity; v == nil || *v != 100 {
		t.Fatalf("dark intensity = %v, want an independent 100", v)
	}

	input.Revision = saved.Revision
	input.Dark = nil
	light.Intensity = nil
	result, err = service.Save(t.Context(), input)
	if err != nil || !result.Changed || result.Project.Light.Background.Intensity != nil {
		t.Fatalf("unspecified intensity must be distinct from zero, got %+v, %v", result, err)
	}
	if v := result.Project.Dark.Background.Intensity; v == nil || *v != 100 {
		t.Fatalf("omitted dark mode lost intensity, got %v", v)
	}

	input.Revision = result.Project.Revision
	input.Light = &appearance.ModeTheme{Background: &appearance.Background{Fill: "palette", Intensity: new(60)}}
	result, err = service.Save(t.Context(), input)
	if err != nil || !result.Changed || result.Project.Light != nil {
		t.Fatalf("palette must clear the background, got %+v, %v", result, err)
	}
}

func TestSaveRejectsOutOfRangeBackgroundIntensityBeforeReading(t *testing.T) {
	t.Parallel()

	store := &projectStore{current: project.Default()}
	input := store.current
	input.Light = &appearance.ModeTheme{Background: &appearance.Background{Fill: "solid", Start: "#FFFFFF", Intensity: new(-1)}}
	input.Dark = &appearance.ModeTheme{Background: &appearance.Background{
		Fill: "gradient", Start: "#112233", End: "#778899", Intensity: new(101),
	}}
	_, err := project.NewService(store, allowSave).Save(t.Context(), input)
	validation, ok := errors.AsType[*appearance.ValidationError](err)
	if !ok || len(validation.Fields) != 2 || store.reads != 0 || store.writes != 0 {
		t.Fatalf("save error = %v, reads = %d, writes = %d", err, store.reads, store.writes)
	}
	for _, key := range []string{"light.background.intensity", "dark.background.intensity"} {
		if validation.Fields[key] != "Choose an intensity from 0 to 100." {
			t.Fatalf("missing intensity error on %s in %v", key, validation.Fields)
		}
	}
}

func TestSaveRejectsStaleRevision(t *testing.T) {
	t.Parallel()

	t.Run("before writing even when values match", func(t *testing.T) {
		t.Parallel()

		current := project.Default()
		current.Revision = "2"
		store := &projectStore{current: current}
		service := project.NewService(store, allowSave)

		_, err := service.Save(t.Context(), project.Default())
		if conflict, ok := errors.AsType[*appearance.ConflictError](err); !ok || conflict.Current.Revision != current.Revision {
			t.Fatalf("save error %v, want conflict with revision %s", err, current.Revision)
		}
		if store.writes != 0 {
			t.Fatalf("save attempted %d writes with a stale revision", store.writes)
		}
	})

	t.Run("when conditional write loses the race", func(t *testing.T) {
		t.Parallel()

		store := &projectStore{current: project.Default(), loseRace: true}
		service := project.NewService(store, allowSave)
		input := store.current
		input.Palette = "graphite"

		_, err := service.Save(t.Context(), input)
		conflict, ok := errors.AsType[*appearance.ConflictError](err)
		if !ok || conflict.Current.Revision != "2" || conflict.Current.Palette != "violet" || store.reads != 2 {
			t.Fatalf("save conflict %+v, %v, reads = %d", conflict, err, store.reads)
		}
	})
}

func TestSaveChecksPermissionBeforeValidation(t *testing.T) {
	t.Parallel()

	store := &projectStore{current: project.Default()}
	service := project.NewService(store, nil)

	_, err := service.Save(t.Context(), appearance.Project{})
	if !errors.Is(err, resource.ErrForbidden) || store.reads != 0 || store.writes != 0 {
		t.Fatalf("denied save error = %v, reads = %d, writes = %d", err, store.reads, store.writes)
	}

	service = project.NewService(store, allowSave)
	_, err = service.Save(t.Context(), appearance.Project{})
	if validation, ok := errors.AsType[*appearance.ValidationError](err); !ok || validation.Fields["revision"] == "" {
		t.Fatalf("save error = %v, want revision validation error", err)
	}
	if store.reads != 0 || store.writes != 0 {
		t.Fatalf("invalid save read %d times and wrote %d times", store.reads, store.writes)
	}
}

func allowSave(context.Context) error { return nil }

type projectStore struct {
	current       appearance.Project
	reads, writes int
	loseRace      bool
}

func (s *projectStore) Read(context.Context) (appearance.Project, error) {
	s.reads++
	return s.current, nil
}

func (s *projectStore) ReadForSave(ctx context.Context) (appearance.Project, error) {
	return s.Read(ctx)
}

func (s *projectStore) CompareAndSwap(_ context.Context, _, _ int64, next appearance.Project) (bool, error) {
	s.writes++
	if s.loseRace {
		s.current.Palette = "violet"
		s.current.Revision = "2"
		return false, nil
	}

	s.current = next
	return true, nil
}

func TestDesignNormalizesAndPreservesOmittedSettings(t *testing.T) {
	t.Parallel()

	store := &projectStore{current: project.Default()}
	service := project.NewService(store, allowSave)
	input := store.current
	input.Design = &appearance.Design{
		Font: "humanist", Radius: "round", Density: "compact", TextSize: "large",
		GradientSpeed: "slow",
		Light: &appearance.Surfaces{Sidebar: &appearance.Background{
			Fill: "gradient", Start: "#aabbcc", End: "#bbccdd", Intensity: new(0),
		}},
		Dark: &appearance.Surfaces{Header: &appearance.Background{Fill: "solid", Start: "#123456", Intensity: new(20)}},
	}
	saved, err := service.Save(t.Context(), input)
	if err != nil || !saved.Changed {
		t.Fatalf("save design: %v, %v", saved, err)
	}
	design := saved.Project.Design
	if design == nil || design.Light.Sidebar.Start != "#AABBCC" || *design.Light.Sidebar.Intensity != 0 ||
		design.Dark.Header.Start != "#123456" || design.GradientSpeed != "slow" {
		t.Fatalf("unexpected design: %+v", design)
	}
	oldClient := saved.Project
	oldClient.Design = nil
	oldClient.Palette = "violet"
	updated, err := service.Save(t.Context(), oldClient)
	if err != nil || updated.Project.Design == nil || updated.Project.Design.Font != "humanist" ||
		updated.Project.Design.GradientSpeed != "slow" {
		t.Fatalf("lost design: %+v %v", updated, err)
	}
	empty := updated.Project
	empty.Design = &appearance.Design{}
	reset, err := service.Save(t.Context(), empty)
	if err != nil || !reset.Changed || reset.Project.Design != nil {
		t.Fatalf("did not reset: %+v %v", reset, err)
	}
}

func TestRejectInvalidDesign(t *testing.T) {
	t.Parallel()

	input := project.Default()
	input.Design = &appearance.Design{
		Font: "external", Density: "zero", GradientSpeed: "10ms",
		Dark: &appearance.Surfaces{Header: &appearance.Background{Fill: "gradient", Start: "#111111", Intensity: new(101)}},
	}
	store := &projectStore{current: project.Default()}
	_, err := project.NewService(store, allowSave).Save(t.Context(), input)
	var invalid *appearance.ValidationError
	if !errors.As(err, &invalid) || len(invalid.Fields) != 5 || invalid.Fields["design.gradientSpeed"] == "" {
		t.Fatalf("invalid design: %v", err)
	}
}

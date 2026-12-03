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

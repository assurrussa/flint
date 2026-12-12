// Package project implements the transport-independent project appearance operations.
package project

import (
	"context"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strconv"

	"github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/resource"
)

const (
	// FirstRevision is the revision of the initial project appearance.
	FirstRevision  = 1
	defaultPalette = "flint"
	fillPalette    = "palette"
	fillSolid      = "solid"
	fillGradient   = "gradient"
)

// Store reads project appearance and conditionally replaces it.
type Store interface {
	Read(ctx context.Context) (appearance.Project, error)
	// ReadForSave returns the current state for comparing the expected revision.
	ReadForSave(ctx context.Context) (appearance.Project, error)
	CompareAndSwap(ctx context.Context, expectedRevision, nextRevision int64, next appearance.Project) (bool, error)
}

// Service executes project appearance operations for a caller admitted to the panel.
type Service struct {
	store     Store
	authorize func(context.Context) error
}

// NewService binds the project store and the operation policy. A nil policy denies saves.
func NewService(store Store, authorize func(context.Context) error) Service {
	return Service{store: store, authorize: authorize}
}

// Default returns the initial project appearance independent of storage.
func Default() appearance.Project {
	return appearance.Project{
		Palette:  defaultPalette,
		Fill:     fillPalette,
		Revision: strconv.FormatInt(FirstRevision, 10),
	}
}

// Read returns the appearance visible to the caller's context.
func (s Service) Read(ctx context.Context) (appearance.Project, error) {
	return s.store.Read(ctx)
}

// CanSave checks the operation policy for the caller.
func (s Service) CanSave(ctx context.Context) error {
	if s.authorize == nil {
		return resource.ErrForbidden
	}

	return s.authorize(ctx)
}

// Save checks the operation policy and applies the command.
func (s Service) Save(ctx context.Context, input appearance.Project) (appearance.Outcome, error) {
	execute, err := s.PrepareSave(ctx)
	if err != nil {
		return appearance.Outcome{}, err
	}

	return execute(input)
}

// PrepareSave checks access before an adapter obtains input for this command.
func (s Service) PrepareSave(ctx context.Context) (func(appearance.Project) (appearance.Outcome, error), error) {
	if err := s.CanSave(ctx); err != nil {
		return nil, err
	}

	return func(input appearance.Project) (appearance.Outcome, error) {
		return s.save(ctx, input)
	}, nil
}

func (s Service) save(ctx context.Context, input appearance.Project) (appearance.Outcome, error) {
	revision, err := validateProject(input)
	if err != nil {
		return appearance.Outcome{}, err
	}
	current, err := s.store.ReadForSave(ctx)
	if err != nil {
		return appearance.Outcome{}, err
	}
	if current.Revision != input.Revision {
		return appearance.Outcome{}, &appearance.ConflictError{Current: current}
	}

	// Older clients omit the mode overrides. An explicit empty mode clears it.
	if input.Design == nil {
		input.Design = current.Design
	}
	if input.Light == nil {
		input.Light = current.Light
	}
	if input.Dark == nil {
		input.Dark = current.Dark
	}
	input = normalizeProject(input)
	if reflect.DeepEqual(input, normalizeProject(current)) {
		return appearance.Outcome{Project: current}, nil
	}
	if revision == math.MaxInt64 {
		return appearance.Outcome{}, errors.New("flint: appearance revision limit reached")
	}

	next := revision + 1
	input.Revision = strconv.FormatInt(next, 10)
	changed, err := s.store.CompareAndSwap(ctx, revision, next, input)
	if err != nil {
		return appearance.Outcome{}, err
	}
	if changed {
		return appearance.Outcome{Project: input, Changed: true}, nil
	}

	current, err = s.store.ReadForSave(ctx)
	if err != nil {
		return appearance.Outcome{}, err
	}

	return appearance.Outcome{}, &appearance.ConflictError{Current: current}
}

func normalizeProject(project appearance.Project) appearance.Project {
	project.Start, project.End = normalizeStops(project.Fill, project.Start, project.End)
	project.Design = normalizeDesign(project.Design)
	project.Light = normalizeMode(project.Light)
	project.Dark = normalizeMode(project.Dark)
	return project
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func validateProject(input appearance.Project) (int64, error) {
	fields := make(map[string]string)
	switch input.Palette {
	case defaultPalette, "ocean", "graphite", "emerald", "violet", "mono":
	default:
		fields["palette"] = "Choose a supported palette."
	}

	switch input.Fill {
	case fillPalette, fillSolid, fillGradient:
	default:
		fields["fill"] = "Choose a supported button fill."
	}

	validateStops(fields, "", input.Fill, input.Start, input.End)
	validateDesign(fields, input.Design)
	validateMode(fields, "light.", input.Light)
	validateMode(fields, "dark.", input.Dark)

	revision, err := strconv.ParseInt(input.Revision, 10, 64)
	if err != nil || revision < FirstRevision || strconv.FormatInt(revision, 10) != input.Revision {
		fields["revision"] = "Provide a valid appearance revision."
	}
	if len(fields) > 0 {
		return 0, &appearance.ValidationError{Fields: fields}
	}

	return revision, nil
}

func validColor(value string, required bool) bool {
	return (value == "" && !required) || hexColor.MatchString(value)
}

package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"

	"example.test/flint-consumer/bootstrap"
	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type demoStaffMember struct {
	ID         string
	Name       string
	Department string
	JobTitle   string
	Extension  string
	Version    int
}

func runStaffProfilesDemo(env *config.Env) error {
	var mu sync.Mutex
	directory := map[string]*demoStaffMember{
		"emp-1": {ID: "emp-1", Name: "Alice Chen", Department: "Engineering", JobTitle: "Backend Engineer", Extension: "101", Version: 1},
		"emp-2": {ID: "emp-2", Name: "Boris Volkov", Department: "Engineering", JobTitle: "QA Lead", Extension: "102", Version: 1},
		"emp-3": {ID: "emp-3", Name: "Clara Ruiz", Department: "Finance", JobTitle: "Controller", Extension: "301", Version: 1},
	}

	staffMod := flint.StaffProfiles(flint.StaffProfileOptions{
		Path:   "/staff",
		Title:  "Staff",
		Titles: map[string]string{"ru": "Сотрудники"},
		Fields: []flint.ProfileField{
			{Key: "job_title", Label: "Job title", Labels: map[string]string{"ru": "Должность"}, Required: true},
			{Key: "extension", Label: "Extension", Labels: map[string]string{"ru": "Внутренний номер"}},
		},
		List: func(_ context.Context, _ flint.Principal, q flint.StaffListQuery) (flint.StaffListPage, error) {
			mu.Lock()
			defer mu.Unlock()
			var items []flint.StaffListItem
			for _, m := range directory {
				if m.Department != "Engineering" {
					continue
				}
				if q.Search != "" && !strings.Contains(strings.ToLower(m.Name), strings.ToLower(q.Search)) {
					continue
				}
				items = append(items, flint.StaffListItem{
					ID:       m.ID,
					Name:     m.Name,
					Subtitle: m.Department,
					Values:   map[string]string{"job_title": m.JobTitle, "extension": m.Extension},
					Editable: true,
				})
			}
			slices.SortFunc(items, func(a, b flint.StaffListItem) int { return strings.Compare(a.ID, b.ID) })
			return flint.StaffListPage{Items: items, Page: q.Page, PageSize: q.PageSize, Total: len(items)}, nil
		},
		Authorize: func(_ context.Context, _ flint.Principal, targetID string) (flint.StaffFieldGrants, error) {
			mu.Lock()
			defer mu.Unlock()
			m, ok := directory[targetID]
			if !ok {
				return flint.StaffFieldGrants{}, resource.ErrNotFound
			}
			if m.Department != "Engineering" {
				return flint.StaffFieldGrants{}, resource.ErrForbidden
			}
			return flint.StaffFieldGrants{
				Readable: []string{"job_title", "extension"},
				Editable: []string{"job_title", "extension"},
			}, nil
		},
		Load: func(_ context.Context, _ flint.Principal, targetID string, allowed []string) (flint.StaffRecord, error) {
			mu.Lock()
			defer mu.Unlock()
			m, ok := directory[targetID]
			if !ok {
				return flint.StaffRecord{}, resource.ErrNotFound
			}
			all := map[string]string{"job_title": m.JobTitle, "extension": m.Extension}
			vals := make(map[string]string, len(allowed))
			for _, k := range allowed {
				vals[k] = all[k]
			}
			return flint.StaffRecord{
				ID:       m.ID,
				Version:  strconv.Itoa(m.Version),
				Name:     m.Name,
				Subtitle: m.Department,
				Values:   vals,
			}, nil
		},
		Validate: func(_ context.Context, _ flint.Principal, _ string, values map[string]string) (map[string]string, error) {
			errs := map[string]string{}
			if ext, ok := values["extension"]; ok && len(ext) > 8 {
				errs["extension"] = "Extension must be 8 characters or fewer."
			}
			return errs, nil
		},
		Save: func(_ context.Context, _ flint.Principal, targetID string, in flint.StaffSaveInput) (flint.StaffSaveResult, error) {
			mu.Lock()
			defer mu.Unlock()
			m, ok := directory[targetID]
			if !ok {
				return flint.StaffSaveResult{}, resource.ErrNotFound
			}
			if strconv.Itoa(m.Version) != in.ExpectedVersion {
				return flint.StaffSaveResult{}, flint.ErrStaffVersionConflict
			}
			changed := false
			if v, ok := in.Values["job_title"]; ok && v != m.JobTitle {
				m.JobTitle = v
				changed = true
			}
			if v, ok := in.Values["extension"]; ok && v != m.Extension {
				m.Extension = v
				changed = true
			}
			if changed {
				m.Version++
			}
			return flint.StaffSaveResult{Version: strconv.Itoa(m.Version), Changed: changed}, nil
		},
	})

	host, panel := bootstrap.BuildWithModules(env, func(modules []flint.Module) []flint.Module {
		return append(modules, staffMod)
	})
	return panel.Run(host)
}

package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"

	"example.test/flint-consumer/bootstrap"
	"go.laravel.com/config"
	"go.laravel.com/date"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type demoStaffMember struct {
	ID         string
	Name       string
	Department string
	JobTitle   string
	Extension  string
	WorkMode   string
	OnCall     bool
	StartDate  string
	Notes      string
	Version    int
}

func runStaffProfilesDemo(env *config.Env) error {
	var mu sync.Mutex
	directory := map[string]*demoStaffMember{
		"emp-1": {
			ID: "emp-1", Name: "Alice Chen", Department: "Engineering",
			JobTitle: "Backend Engineer", Extension: "101",
			WorkMode: "remote", OnCall: true, StartDate: "2025-03-01", Notes: "Core platform",
			Version: 1,
		},
		"emp-2": {
			ID: "emp-2", Name: "Boris Volkov", Department: "Engineering",
			JobTitle: "QA Lead", Extension: "102",
			WorkMode: "hybrid", OnCall: false, StartDate: "2024-09-15", Notes: "",
			Version: 1,
		},
		"emp-3": {
			ID: "emp-3", Name: "Clara Ruiz", Department: "Finance",
			JobTitle: "Controller", Extension: "301",
			WorkMode: "onsite", OnCall: false, StartDate: "2023-01-10", Notes: "",
			Version: 1,
		},
	}

	staffMod := flint.StaffProfiles(flint.StaffProfileOptions{
		Path:   "/staff",
		Title:  "Staff",
		Titles: map[string]string{"ru": "Сотрудники"},
		Sections: []flint.ProfileSection{
			{
				Key:    "contact",
				Title:  "Role & Contact",
				Titles: map[string]string{"ru": "Роль и контакты"},
				Fields: []flint.ProfileField{
					{Key: "job_title", Kind: flint.ProfileText, Label: "Job title", Labels: map[string]string{"ru": "Должность"}, Required: true},
					{Key: "extension", Kind: flint.ProfileText, Label: "Extension", Labels: map[string]string{"ru": "Внутренний номер"}},
					{
						Key: "work_mode", Kind: flint.ProfileSelect, Label: "Work mode",
						Labels: map[string]string{"ru": "Формат работы"},
						Options: []flint.ProfileOption{
							{Value: "remote", Label: "Remote", Labels: map[string]string{"ru": "Удалённо"}},
							{Value: "hybrid", Label: "Hybrid", Labels: map[string]string{"ru": "Гибрид"}},
							{Value: "onsite", Label: "On-site", Labels: map[string]string{"ru": "В офисе"}},
						},
					},
				},
			},
			{
				Key:    "schedule",
				Title:  "Schedule & Notes",
				Titles: map[string]string{"ru": "График и заметки"},
				Fields: []flint.ProfileField{
					{Key: "on_call", Kind: flint.ProfileBoolean, Label: "On-call rotation", Labels: map[string]string{"ru": "Дежурства"}},
					{Key: "start_date", Kind: flint.ProfileDate, Label: "Start date", Labels: map[string]string{"ru": "Дата выхода"}},
					{Key: "notes", Kind: flint.ProfileTextarea, Label: "Notes", Labels: map[string]string{"ru": "Заметки"}},
				},
			},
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
					Values: flint.ProfileValues{
						"job_title":  m.JobTitle,
						"extension":  m.Extension,
						"work_mode":  m.WorkMode,
						"on_call":    m.OnCall,
						"start_date": m.StartDate,
						"notes":      m.Notes,
					},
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
			all := []string{"job_title", "extension", "work_mode", "on_call", "start_date", "notes"}
			return flint.StaffFieldGrants{Readable: all, Editable: all}, nil
		},
		Load: func(_ context.Context, _ flint.Principal, targetID string, allowed []string) (flint.StaffRecord, error) {
			mu.Lock()
			defer mu.Unlock()
			m, ok := directory[targetID]
			if !ok {
				return flint.StaffRecord{}, resource.ErrNotFound
			}
			var startVal any
			if m.StartDate != "" {
				if parsed, err := date.Parse(m.StartDate); err == nil {
					startVal = parsed
				}
			}
			all := flint.ProfileValues{
				"job_title":  m.JobTitle,
				"extension":  m.Extension,
				"work_mode":  m.WorkMode,
				"on_call":    m.OnCall,
				"start_date": startVal,
				"notes":      m.Notes,
			}
			vals := make(flint.ProfileValues, len(allowed))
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
		Validate: func(_ context.Context, _ flint.Principal, _ string, values flint.ProfileValues) (map[string]string, error) {
			errs := map[string]string{}
			if ext, ok := values.String("extension"); ok && len(ext) > 8 {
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
			if v, ok := in.Values.String("job_title"); ok && v != m.JobTitle {
				m.JobTitle = v
				changed = true
			}
			if v, ok := in.Values.String("extension"); ok && v != m.Extension {
				m.Extension = v
				changed = true
			}
			if v, ok := in.Values.String("work_mode"); ok && v != m.WorkMode {
				m.WorkMode = v
				changed = true
			}
			if b, ok := in.Values.Bool("on_call"); ok && b != m.OnCall {
				m.OnCall = b
				changed = true
			}
			if in.Values.Has("start_date") {
				nextDate := ""
				if !in.Values.IsNull("start_date") {
					if d, ok := in.Values.Date("start_date"); ok {
						nextDate = d.String()
					}
				}
				if nextDate != m.StartDate {
					m.StartDate = nextDate
					changed = true
				}
			}
			if v, ok := in.Values.String("notes"); ok && v != m.Notes {
				m.Notes = v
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

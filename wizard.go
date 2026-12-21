package flint

import "github.com/assurrussa/flint/internal/laravelmodel"

// Wizard uses the create layout's tabs as steps and adds a review before Create.
type Wizard[T any] = laravelmodel.Wizard[T]

// WizardDrafts enables explicit saving of permitted scalar values for a scoped employee.
type WizardDrafts = laravelmodel.WizardDrafts

// WizardDraft holds one versioned form draft or a completed revision without values.
type WizardDraft = laravelmodel.WizardDraft

// WizardStore lets the application load, replace and retire a draft on the business writer.
type WizardStore = laravelmodel.WizardStore

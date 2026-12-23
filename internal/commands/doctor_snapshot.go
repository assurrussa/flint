package commands

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"runtime/debug"
	"slices"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/vite"
	"golang.org/x/mod/semver"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/buildversion"
	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbacsql"
)

// DoctorConfig describes the selected panel and its optional migration sources.
type DoctorConfig struct {
	AuditSources                   map[string]*db.DB
	Journal                        *audit.Journal
	Client                         panelweb.Client
	CustomClient                   bool
	BasePath, TablePrefix, AppEnv  string
	Vite                           *vite.Vite
	BuiltInAccess, IndependentAuth bool
	RequiresServerRuntime          bool
	BundleError                    string
	SSO                            []db.Migration
	SSOReady                       map[string]func(context.Context) error
}

// Snapshot captures immutable inputs for the diagnostic command at registration.
func Snapshot(cfg DoctorConfig, registry *panelregistry.Registry, bundle clientbundle.Bundle,
	models map[string]laravelmodel.Compiled,
) DoctorSnapshot {
	tables := rbacsql.RequiredTables(cfg.IndependentAuth, cfg.BuiltInAccess)
	modules := make([]string, 0, len(registry.Ordered))
	for _, mod := range registry.Ordered {
		modules = append(modules, mod.ID)
		maps.Copy(tables, panelweb.RequiredTables(mod))
	}

	var journalMigrations []string
	var histories []auditTarget
	var imports []importTarget
	var capabilityErrors []string
	if cfg.Journal != nil {
		journalMigrations = appendUniqueMigrations(nil, cfg.Journal.Migrations())
		for _, key := range slices.Sorted(maps.Keys(cfg.AuditSources)) {
			histories = append(histories, auditTarget{
				name: key, connection: cfg.AuditSources[key],
				migrations: journalMigrations,
			})
		}
	}
	resources := make([]DoctorResource, 0, len(models))
	for _, key := range slices.Sorted(maps.Keys(models)) {
		def := models[key].Definition()
		if err := bundle.CheckCapabilities(def); err != nil {
			capabilityErrors = append(capabilityErrors, err.Error())
		}
		if imp, ok := models[key].(laravelmodel.Importable); ok && imp.CanApplyImport() && imp.ImportConnection() != nil {
			imports = append(imports, importTarget{
				resource: key, connection: imp.ImportConnection(), queued: imp.CanQueueImport(),
			})
		}
		if cfg.Journal != nil {
			if model, ok := models[key].(interface {
				laravelmodel.HistoryDatabase
				HasJournalHistory() bool
			}); ok && model.HasJournalHistory() {
				histories = append(histories, auditTarget{
					resource: key, name: model.HistoryConnectionName(), connection: model.HistoryConnection(),
					migrations: journalMigrations,
				})
			}
		}
		var customComponents []string
		for _, field := range def.Fields {
			if field.Component != "" && !slices.Contains(customComponents, field.Component) {
				customComponents = append(customComponents, field.Component)
			}
		}
		resources = append(resources, DoctorResource{
			Key:              def.Key,
			FieldCount:       len(def.Fields),
			CustomComponents: customComponents,
		})
	}

	// Record history may live on a business connection while export and
	// staff profile events are always written on the application connection.
	if len(journalMigrations) > 0 && slices.ContainsFunc(registry.Ordered, panelweb.WritesPanelJournal) &&
		!slices.ContainsFunc(histories, func(target auditTarget) bool { return target.connection == nil }) {
		histories = append(histories, auditTarget{name: panelWriter, migrations: journalMigrations, strictOnly: true})
	}

	migrationNames := appendUniqueMigrations(make([]string, 0, len(registry.Migrations)), registry.Migrations)
	if cfg.BuiltInAccess {
		migrationNames = appendUniqueMigrations(migrationNames, rbacsql.Migrations())
	}
	if cfg.IndependentAuth {
		maps.Copy(tables, adminauth.RequiredTables(cfg.SSO != nil))
		migrationNames = appendUniqueMigrations(migrationNames, adminauth.Migrations())
		migrationNames = appendUniqueMigrations(migrationNames, rbacsql.AdminSetupMigrations())
		migrationNames = appendUniqueMigrations(migrationNames, cfg.SSO)
	}

	var viteHotFile string
	if cfg.Vite != nil {
		viteHotFile = cfg.Vite.HotFile
	}

	return DoctorSnapshot{
		ClientMetadata:        clientMetadata(bundle.Manifest),
		models:                maps.Clone(models),
		capabilityErrors:      capabilityErrors,
		ssoReady:              maps.Clone(cfg.SSOReady),
		tables:                tables,
		histories:             histories,
		imports:               imports,
		Client:                string(cfg.Client),
		BundleError:           cfg.BundleError,
		Contract:              bundle.Contract,
		BundleVersion:         bundle.Version,
		VerifiedAssets:        len(bundle.AssetHashes),
		CustomClient:          cfg.CustomClient,
		BasePath:              cfg.BasePath,
		TablePrefix:           cfg.TablePrefix,
		IndependentAuth:       cfg.IndependentAuth,
		RequiresServerRuntime: cfg.RequiresServerRuntime,
		AppEnv:                cfg.AppEnv,
		ViteConfigured:        cfg.Vite != nil,
		ViteHotFile:           viteHotFile,
		Modules:               modules,
		RouteCount:            len(registry.Routes),
		NavigationCount:       len(registry.Navigation),
		MigrationNames:        migrationNames,
		ManifestPages:         slices.Clone(bundle.Pages),
		ManifestSlots:         slices.Clone(bundle.Slots),
		ManifestComponents:    slices.Clone(bundle.Components),
		RequiredPages:         maps.Clone(registry.Pages),
		RequiredSlots:         maps.Clone(registry.SlotOwners),
		RequiredSettings:      maps.Clone(registry.SettingSlots),
		RequiredWidgets:       maps.Clone(registry.WidgetComponents),
		Resources:             resources,
	}
}

func clientMetadata(m clientbundle.Manifest) ClientMetadata {
	info, _ := debug.ReadBuildInfo()
	flags := map[string]bool{
		"actionEffects": m.ActionEffects, "galleryEditor": m.GalleryEditor, "htmlEditor": m.HTMLEditor,
		"independentSections": m.IndependentSections, "lazyDetail": m.LazyDetail, "morphToSelect": m.MorphToSelect,
		"relationForms": m.RelationForms, "slugEditor": m.SlugEditor, "softDeleteModes": m.SoftDeleteModes,
		"tableSummaries": m.TableSummaries, "treePicker": m.TreePicker,
	}
	enabled := make([]string, 0, len(flags))
	for name, active := range flags {
		if active {
			enabled = append(enabled, name)
		}
	}
	slices.Sort(enabled)
	metadata := ClientMetadata{GoModuleVersion: buildversion.ModuleVersion(info), Capabilities: enabled}
	// Host-provided build labels are optional. Avoid printing arbitrary manifest
	// text in the console or treating an invalid digest as a verified identity.
	if len(m.SDKVersion) <= 256 && semver.IsValid("v"+m.SDKVersion) {
		metadata.SDKVersion = m.SDKVersion
	}
	if len(m.SDKFingerprint) == sha256.Size*2 {
		if _, err := hex.DecodeString(m.SDKFingerprint); err == nil {
			metadata.SDKFingerprint = m.SDKFingerprint
		}
	}
	return metadata
}

func appendUniqueMigrations(names []string, extra []db.Migration) []string {
	for _, m := range extra {
		if m.Name != "" && !slices.Contains(names, m.Name) {
			names = append(names, m.Name)
		}
	}
	return names
}

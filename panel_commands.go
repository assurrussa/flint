package flint

import (
	"context"
	"fmt"
	"maps"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/commands"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/internal/rbacsql"
)

func (p *Panel) registerCommands(
	registrar *laravel.Registrar,
	handler *panelHandler,
	bundle clientBundle,
	prefix string,
	invitation *invitationPanel,
) {
	security := handler.config.adminSecurity
	registrar.Commands(
		&prepareCommand{client: p.config.Client},
		commands.MakeResourceCommand(),
		commands.MakePageCommand(string(p.config.Client)),
		commands.MakeModuleCommand(),
		commands.MakeWidgetCommand(string(p.config.Client)),
		commands.DoctorCommand(p.doctorSnapshot(registrar, handler, bundle, prefix)),
	)
	registrar.Commands(p.accessBootstrapCommand(prefix))

	admin := append(p.adminProvisionCommands(prefix), adminauth.PasswordCommand(prefix, security))
	for _, command := range admin {
		registrar.Commands(requiring(command, p.config.independentAuth,
			"enable IndependentAuth (FLINT_INDEPENDENT_AUTH=true in the starter)"))
	}

	recovery := invitationRecoveryCommand{}
	if invitation != nil {
		recovery.service = invitation.service
	}
	registrar.Commands(requiring(recovery, invitation != nil,
		"enable AdminInvitations (FLINT_ADMIN_INVITATIONS=true in the starter)"))
}

func (p *Panel) doctorSnapshot(
	registrar *laravel.Registrar,
	handler *panelHandler,
	bundle clientBundle,
	prefix string,
) commands.DoctorSnapshot {
	modules := make([]string, 0, len(handler.registry.Ordered))
	for _, mod := range handler.registry.Ordered {
		modules = append(modules, mod.ID)
	}

	resources := make([]commands.DoctorResource, 0, len(handler.operations.resources))
	for _, key := range slices.Sorted(maps.Keys(handler.operations.resources)) {
		def := handler.operations.resources[key].Definition()
		var customComponents []string
		for _, field := range def.Fields {
			if field.Component != "" && !slices.Contains(customComponents, field.Component) {
				customComponents = append(customComponents, field.Component)
			}
		}
		resources = append(resources, commands.DoctorResource{
			Key:              def.Key,
			FieldCount:       len(def.Fields),
			CustomComponents: customComponents,
		})
	}

	migrationNames := collectMigrationNames(handler.registry.Migrations)
	if p.setupUsesBuiltInAccess() {
		migrationNames = appendUniqueMigrations(migrationNames, rbacsql.Migrations())
	}
	if p.config.independentAuth {
		migrationNames = appendUniqueMigrations(migrationNames, adminauth.Migrations())
		migrationNames = appendUniqueMigrations(migrationNames, rbacsql.AdminSetupMigrations())
		if p.config.adminSSO != nil {
			migrationNames = appendUniqueMigrations(migrationNames, []db.Migration{
				adminauth.SSOLinkMigration(), adminauth.SSOLinkIndexMigration(),
			})
			migrationNames = appendUniqueMigrations(migrationNames, p.config.adminSSO.Migrations())
		}
	}

	var viteHotFile string
	if p.config.Vite != nil {
		viteHotFile = p.config.Vite.HotFile
	}

	return commands.DoctorSnapshot{
		Client:             string(p.config.Client),
		Contract:           clientbundle.Contract,
		BundleVersion:      bundle.Version,
		CustomClient:       p.config.ClientFS != nil,
		BasePath:           p.config.BasePath,
		TablePrefix:        prefix,
		IndependentAuth:    p.config.independentAuth,
		AppEnv:             string(registrar.Config().App.Env),
		ViteConfigured:     p.config.Vite != nil,
		ViteHotFile:        viteHotFile,
		Modules:            modules,
		RouteCount:         len(handler.registry.Routes),
		NavigationCount:    len(handler.registry.Navigation),
		MigrationNames:     migrationNames,
		ManifestPages:      slices.Clone(bundle.Pages),
		ManifestSlots:      slices.Clone(bundle.Slots),
		ManifestComponents: slices.Clone(bundle.Components),
		RequiredPages:      maps.Clone(handler.registry.Pages),
		RequiredSlots:      maps.Clone(handler.registry.SlotOwners),
		RequiredSettings:   maps.Clone(handler.registry.SettingSlots),
		RequiredWidgets:    maps.Clone(handler.registry.WidgetComponents),
		Resources:          resources,
	}
}

func collectMigrationNames(migrations []db.Migration) []string {
	names := make([]string, 0, len(migrations))
	for _, m := range migrations {
		if m.Name != "" && !slices.Contains(names, m.Name) {
			names = append(names, m.Name)
		}
	}
	return names
}

func appendUniqueMigrations(names []string, extra []db.Migration) []string {
	for _, m := range extra {
		if m.Name != "" && !slices.Contains(names, m.Name) {
			names = append(names, m.Name)
		}
	}
	return names
}

func (p *Panel) accessBootstrapCommand(prefix string) laravel.Command {
	var verify func(context.Context, Principal) error
	if p.config.access != nil {
		verify = p.config.access.VerifyBootstrapTarget
	}
	independent := p.config.independentAuth
	requireVerifier := !independent || p.hasCustomAdmission() || p.config.Authorize != nil
	publish := func(ctx context.Context, generation uint64) error {
		bus, err := p.accessBus(ctx, prefix)
		if err != nil {
			return err
		}
		return rbaccache.Publish(ctx, bus, generation)
	}
	command := rbacsql.BootstrapCommand(prefix, independent, !p.hasCustomAdmission(), verify, publish)
	if !p.setupUsesBuiltInAccess() {
		return requiring(command, false, "configure built-in Flint Access (without a custom source)")
	}
	return requiring(command, !requireVerifier || verify != nil, "configure Access.VerifyBootstrapTarget")
}

// Only disabled commands are wrapped. Enabled commands are still parsed and
// executed by Laravel directly. Disabled commands retain their argument help.
func requiring(command laravel.Command, enabled bool, remedy string) laravel.Command {
	if enabled {
		return command
	}
	return unavailableCommand{Command: command, remedy: remedy}
}

type unavailableCommand struct {
	laravel.Command
	remedy string
}

func (c unavailableCommand) Arguments() []laravel.Argument {
	if command, ok := c.Command.(interface{ Arguments() []laravel.Argument }); ok {
		return command.Arguments()
	}
	return nil
}

func (c unavailableCommand) Run(context.Context, *console.Console) error {
	return fmt.Errorf("%s is unavailable: %s", c.Name(), c.remedy)
}

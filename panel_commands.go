package flint

import (
	"context"
	"slices"
	"strings"

	laravel "go.laravel.com"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/commands"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/internal/rbacsql"
)

func (p *Panel) registerCommands(
	registrar *laravel.Registrar,
	handler *panelHandler,
	bundle clientBundle,
	bundleErrText string,
	prefix string,
	invitation *invitationPanel,
) {
	security := handler.config.adminSecurity
	ssoReady := make(map[string]func(context.Context) error, len(p.config.adminSSO))
	for _, provider := range p.config.adminSSO {
		ssoReady[provider.Key] = provider.Ready
	}
	needsRuntime := p.config.access != nil || p.config.independentAuth ||
		slices.ContainsFunc(p.modules, func(m Module) bool { return m.ServerRuntime != nil })
	doctor := commands.Snapshot(commands.DoctorConfig{
		Journal: p.config.Journal, AuditSources: handler.operations.auditLog.Databases(),
		Client: p.config.Client, CustomClient: p.config.ClientFS != nil, BasePath: p.config.BasePath, TablePrefix: prefix,
		AppEnv: string(registrar.Config().App.Env), Vite: p.config.Vite, BuiltInAccess: p.setupUsesBuiltInAccess(),
		IndependentAuth: p.config.independentAuth, RequiresServerRuntime: needsRuntime, SSOReady: ssoReady, BundleError: bundleErrText,
		SSO: append(p.config.adminSSO.LinkMigrations(), p.config.adminSSO.Migrations()...),
	}, handler.registry, bundle, handler.operations.resources)
	registrar.Commands(
		commands.InstallCommand(p.config.Client, scaffoldFiles),
		commands.UpgradeCommand(p.config.Client, scaffoldFiles),
		commands.PrepareCommand(p.config.Client, scaffoldFiles),
		commands.MakeResourceCommand(),
		commands.MakePageCommand(string(p.config.Client), p.config.access != nil),
		commands.MakeModuleCommand(p.config.access != nil),
		commands.MakeWidgetCommand(string(p.config.Client), p.config.access != nil),
		commands.MakeFieldCommand(string(p.config.Client)),
		commands.MakeCellCommand(string(p.config.Client)),
		commands.MakeGridCommand(p.config.access != nil),
		commands.MakeFormCommand(p.config.access != nil),
		commands.MakeActionCommand(),
		commands.MakeRelationManagerCommand(),
		commands.DoctorCommand(doctor),
	)
	registrar.Commands(p.accessBootstrapCommand(prefix))

	admin := append(
		p.adminProvisionCommands(prefix),
		adminauth.PasswordCommand(prefix, security),
		adminauth.ListCommand(prefix),
		adminauth.MFAResetCommand(prefix, security),
	)
	for _, command := range admin {
		registrar.Commands(commands.Require(command, p.config.independentAuth,
			"enable IndependentAuth (FLINT_INDEPENDENT_AUTH=true in the starter)"))
	}

	recovery := invitation.RecoveryCommand()
	registrar.Commands(commands.Require(recovery, invitation != nil,
		"enable AdminInvitations (FLINT_ADMIN_INVITATIONS=true in the starter)"))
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
		return commands.Require(command, false, "configure built-in Flint Access (without a custom source)")
	}
	return commands.Require(command, !requireVerifier || verify != nil, "configure Access.VerifyBootstrapTarget")
}

// isCLIScaffoldingArgs reports whether argv invokes an Artisan scaffolding,
// upgrade, listing, or diagnostic command that should remain runnable before
// client UI assets have been built.
func isCLIScaffoldingArgs(args []string) bool {
	for _, raw := range args {
		cmd := strings.TrimSpace(raw)
		if cmd == "" || strings.HasPrefix(cmd, "-") {
			continue
		}
		switch cmd {
		case "list", "help", "migrate", "flint:install", "flint:prepare-ui", "flint:upgrade", "flint:doctor",
			"flint:invitations:recover":
			return true
		}
		return strings.HasPrefix(cmd, "flint:make:") || strings.HasPrefix(cmd, "flint:admin:")
	}
	return false
}

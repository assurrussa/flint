package flint

import (
	"errors"
	"fmt"
	"slices"

	"github.com/assurrussa/flint/internal/panelweb"
)

const independentAuthModuleID = "flint.independent-auth"

// IndependentAuthConfig configures Flint's separate administrator accounts,
// browser sessions, MFA, optional SSO, invitations and default profile.
type IndependentAuthConfig struct {
	// Security configures independent login, MFA, recovery and optional mail.
	Security AdminSecurityConfig
	// SSO is an optional external browser identity provider for IndependentAuth.
	SSO AdminSSO
	// Invitations enables owner-issued invitations for independent accounts.
	Invitations bool
	// FirstAdminSetupToken enables one-time browser setup for an empty installation.
	FirstAdminSetupToken string
	// Profile adds host-owned fields to the built-in independent profile.
	// For a host-owned profile, install flint.Profile instead.
	Profile *ProfileEditor
}

type independentAuthFeature struct {
	cfg IndependentAuthConfig
	err error
}

// IndependentAuth enables Flint's own administrator accounts and a separate
// browser session scoped under the panel's BasePath.
func IndependentAuth(cfg ...IndependentAuthConfig) Module {
	var settings IndependentAuthConfig
	var err error
	if len(cfg) > 1 {
		err = errors.New("flint: expected at most one IndependentAuthConfig")
	} else if len(cfg) == 1 {
		settings = cfg[0]
		if settings.Profile != nil {
			copied := *settings.Profile
			copied.Fields = slices.Clone(copied.Fields)
			settings.Profile = &copied
		}
	}
	module := Module{ID: independentAuthModuleID}
	panelweb.SetModuleFeature(&module, independentAuthFeature{cfg: settings, err: err})
	panelweb.SetCompileHooks(&module, compileIndependentBefore, compileIndependentAfter)
	return module
}

func compileIndependentBefore(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid independent auth compile context")
	}
	if ctx.invitation != nil {
		ctx.modules = append(ctx.modules, ctx.invitation.module(ctx.modules))
	}
	return nil
}

func compileIndependentAfter(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid independent auth compile context")
	}
	for _, page := range []string{accountSecurityPage, guestPage} {
		if !slices.Contains(ctx.bundle.Pages, page) {
			return fmt.Errorf("independent authentication requires page %q in the selected client", page)
		}
	}
	for _, route := range ctx.registry.Routes {
		if isAdminAuthRoute(route.Path) || (ctx.invitation != nil && route.Path == invitationAcceptRoute) {
			return fmt.Errorf("flint: independent authentication reserves %s%s", ctx.panel.config.BasePath, route.Path)
		}
	}
	return nil
}

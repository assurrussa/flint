// Package adminauth exposes Flint's optional independent administrator authentication,
// MFA, SSO, invitation recovery, and guest view helpers.
package adminauth

import (
	"errors"
	"slices"

	"go.laravel.com/web"

	intadminauth "github.com/assurrussa/flint/internal/adminauth"
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/sociallogin"
)

// ModuleID is the stable module identifier for independent administrator authentication.
const ModuleID = "flint.independent-auth"

const (
	// EmailVerificationOff disables email verification for independent accounts.
	EmailVerificationOff = intadminauth.EmailOff
	// EmailVerificationNew requires email verification for newly created accounts.
	EmailVerificationNew = intadminauth.EmailNew
	// EmailVerificationRequired requires email verification for all independent accounts.
	EmailVerificationRequired = intadminauth.EmailRequired
	// MFAOff disables second-factor authentication.
	MFAOff = modadminauth.MFAOff
	// MFAOptional allows administrators to enroll in MFA.
	MFAOptional = modadminauth.MFAOptional
	// MFARequired requires MFA for password sign-in.
	MFARequired = modadminauth.MFARequired
	// SSOCallback is the default SSO callback path under the panel BasePath.
	SSOCallback = modadminauth.AdminSSOCallback
	// InvitationsRecover permits recovering a missing native workflow for a persisted invitation.
	InvitationsRecover = modadminauth.AdminInvitationsRecover
)

var (
	// ErrSSOMFA indicates the SSO provider response lacked required MFA assurance.
	ErrSSOMFA = modadminauth.ErrSSOMFA
	// ErrSSOUnavailable indicates the SSO identity provider is temporarily unavailable.
	ErrSSOUnavailable = modadminauth.ErrSSOUnavailable
)

type (
	// Service exposes independent authentication lifecycle, mail outbox, SSO and realtime session helpers.
	Service = modadminauth.FacadeService
	// Config configures Flint's separate administrator accounts, browser sessions, MFA, optional SSO,
	// invitations and default profile.
	Config = modadminauth.Options
	// SecurityConfig configures optional security features of independent authentication.
	SecurityConfig = modadminauth.AdminSecurityConfig
	// MFAPolicy defines when independent password sign-in needs a second factor.
	MFAPolicy = modadminauth.MFAPolicy
	// EmailVerificationPolicy controls email verification requirements for independent accounts.
	EmailVerificationPolicy = intadminauth.EmailPolicy
	// SSO is the explicit browser identity integration for independent authentication.
	SSO = modadminauth.SSOProvider
	// SSOProvider names one adapter in Config.Providers.
	SSOProvider = modadminauth.Provider
	// SSOWithCallback is supported by providers that can move their browser callback route.
	SSOWithCallback = modadminauth.SSOWithCallback
	// SSOProof contains verified identity and the provider session ownership fence.
	SSOProof = modadminauth.SSOProof
	// SocialProvider selects a Laravel Social driver for independent sign-in.
	SocialProvider = sociallogin.Provider
	// RealtimeSession is an observation of a server-side Flint session.
	RealtimeSession = modadminauth.RealtimeSession
)

// Module enables Flint's own administrator accounts and a separate browser session
// scoped under the panel's BasePath.
func Module(cfg ...Config) panelweb.Module {
	var settings Config
	var err error
	if len(cfg) > 1 {
		err = errors.New("flint: expected at most one adminauth.Config")
	} else if len(cfg) == 1 {
		settings = cfg[0]
		settings.SocialProviders = slices.Clone(settings.SocialProviders)
		settings.Providers = slices.Clone(settings.Providers)
		if settings.Profile != nil {
			copied := *settings.Profile
			copied.Fields = slices.Clone(copied.Fields)
			settings.Profile = &copied
		}
	}
	module := panelweb.Module{ID: ModuleID}
	panelweb.SetModuleFeature(&module, modadminauth.Feature{Config: settings, Err: err})
	return module
}

// GuestView applies Flint's public brand and guest preferences to a host-owned form.
func GuestView(r *web.Request, tablePrefix, name string, data any) *web.Response {
	return modadminauth.GuestAuthView(r, tablePrefix, name, data)
}

package adminauth

import (
	"context"

	"go.laravel.com/web"
)

// Feature carries module configuration captured by independent auth registration before compilation.
type Feature struct {
	Config Options
	Err    error
}

// FacadeService exposes independent authentication lifecycle, mail outbox, SSO and realtime session helpers.
type FacadeService struct {
	resolve func() *Service
}

// NewFacadeService binds panel-owned independent auth resolution to a value facade.
func NewFacadeService(resolve func() *Service) FacadeService {
	return FacadeService{resolve: resolve}
}

func (s FacadeService) svc() *Service { return s.resolve() }

// RunMail runs the independent authentication outbox until ctx is canceled.
// The caller supplies the server's Laravel application context and joins on shutdown.
func (s FacadeService) RunMail(ctx context.Context) error { return s.svc().RunAuthMail(ctx) }

// RunMailCleanup clears expired outbox payloads without sending mail.
// Run it instead of RunMail when independent authentication has no transport.
// Supply the server's Laravel application context and join it on shutdown.
func (s FacadeService) RunMailCleanup(ctx context.Context) error {
	return s.svc().RunAuthMailCleanup(ctx)
}

// MailReady reports the outbox database's last observed status.
func (s FacadeService) MailReady() bool { return s.svc().AuthMailReady() }

// ReportRecovery reports a spent recovery token in the server configuration.
func (s FacadeService) ReportRecovery(ctx context.Context) error {
	return s.svc().ReportAdminRecovery(ctx)
}

// ReportSetup checks the startup status after migrations. A retained
// token is safe to ignore once the persistent setup fence has closed.
func (s FacadeService) ReportSetup(ctx context.Context) error {
	return s.svc().ReportAdminSetup(ctx)
}

// SessionMiddleware loads the separate Flint cookie and checks its
// CSRF token on a bare HTTP route beneath BasePath, such as its broadcasting/auth route.
func (s FacadeService) SessionMiddleware(r *web.Request, next web.Next) *web.Response {
	return s.svc().IndependentSessionMiddleware(r, next)
}

// RealtimeIdentity admits only durable sessions loaded by Flint's
// middleware. A pending MFA session and a Laravel host session both deny.
func (s FacadeService) RealtimeIdentity(r *web.Request) (RealtimeSession, error) {
	return s.svc().IndependentRealtimeIdentity(r)
}

// ReadRealtimeSession checks a previous binding using the writer
// database and the caller's registered Laravel application context.
func (s FacadeService) ReadRealtimeSession(ctx context.Context, reference string) (RealtimeSession, error) {
	return s.svc().ReadIndependentRealtimeSession(ctx, reference)
}

// SSOCallbackPath returns the browser callback route for this panel.
func (s FacadeService) SSOCallbackPath() string { return s.svc().AdminSSOCallbackPath() }

// ReadySSO retires removed SSO providers and checks configured provider readiness.
func (s FacadeService) ReadySSO(ctx context.Context) error { return s.svc().ReadyAdminSSO(ctx) }

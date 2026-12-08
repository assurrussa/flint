package flint

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/internal/rbacsql"
)

const adminSetupPath = "/auth/register"

func validateAdminSetup(cfg Config) error {
	if cfg.FirstAdminSetupToken == "" {
		return nil
	}
	if !cfg.IndependentAuth {
		return errors.New("flint: first administrator setup requires IndependentAuth")
	}
	token, err := hex.DecodeString(cfg.FirstAdminSetupToken)
	if err != nil || len(token) != sha256.Size {
		return errors.New("flint: FIRST_ADMIN_SETUP_TOKEN must contain 32 random bytes encoded as hex")
	}
	return nil
}

func (p *Panel) setupUsesBuiltInAccess() bool {
	return p.config.Access != nil && p.config.Access.Source == nil
}

// ReportAdminSetup checks the startup status after migrations. A retained
// token is safe to ignore once the persistent setup fence has closed.
func (p *Panel) ReportAdminSetup(ctx context.Context) error {
	if p.config.FirstAdminSetupToken == "" {
		return nil
	}
	ops := p.operations.Load()
	if ops == nil {
		return ErrPanelNotRegistered
	}
	available, err := rbacsql.AdminSetupAvailable(panelstore.WithPrefix(ctx, ops.prefix))
	if err != nil {
		return err
	}
	if !available {
		slog.WarnContext(ctx, "Flint administrator setup is closed. Remove the one-time setting from the environment.",
			"setting", "FIRST_ADMIN_SETUP_TOKEN")
	}
	return nil
}

func (h *panelHandler) registerAdminSetup(group *routing.Router) {
	if h.config.FirstAdminSetupToken == "" {
		return
	}
	group.Get(adminSetupPath, h.showAdminSetup).Name("flint.admin.setup")
	group.Post(adminSetupPath, h.submitAdminSetup).
		Middleware(middleware.ThrottlePerMinute(6).WithBucket("flint.admin.setup")).Name("flint.admin.setup.submit")
}

func (h *panelHandler) adminSetupAvailable(r *web.Request) bool {
	if h.config.FirstAdminSetupToken == "" {
		return false
	}
	available, err := rbacsql.AdminSetupAvailable(r.Context())
	if err != nil {
		r.Report(err)
	}
	return available
}

func (h *panelHandler) showAdminSetup(r *web.Request) *web.Response {
	if !h.adminSetupAvailable(r) {
		return web.Abort(http.StatusNotFound)
	}
	return h.adminSetupPage(r, "", http.StatusOK)
}

func (h *panelHandler) adminSetupPage(r *web.Request, message string, status int) *web.Response {
	return guestAuthPage(r, "flint::admin_setup", map[string]any{
		"setupURL": h.url(adminSetupPath), "loginURL": h.config.LoginURL, "message": message,
	}, "Set up the first administrator", status, false)
}

func (h *panelHandler) submitAdminSetup(r *web.Request) *web.Response {
	if !h.adminSetupAvailable(r) {
		return web.Abort(http.StatusNotFound)
	}
	var form struct {
		Email        string `json:"email"`
		Password     string `json:"password"`
		Confirmation string `json:"confirmation"`
		Token        string `json:"token"`
	}
	if err := r.BindInto(&form); err != nil || len(form.Token) != sha256.Size*2 {
		return h.adminSetupPage(r, "Check the setup token and form fields.", http.StatusUnprocessableEntity)
	}
	expected := sha256.Sum256([]byte(strings.ToLower(h.config.FirstAdminSetupToken)))
	provided := sha256.Sum256([]byte(strings.ToLower(form.Token)))
	if subtle.ConstantTimeCompare(expected[:], provided[:]) != 1 {
		return h.adminSetupPage(r, "Check the setup token and form fields.", http.StatusUnprocessableEntity)
	}
	if form.Password != form.Confirmation {
		return h.adminSetupPage(r, "The passwords do not match.", http.StatusUnprocessableEntity)
	}

	email, digest, err := adminauth.PrepareAdminCredentials(r.Context(), form.Email, form.Password)
	if err != nil {
		return h.adminSetupPage(r, "Enter a valid email and a password of at least 12 characters.", http.StatusUnprocessableEntity)
	}
	const action = "admin.setup.web"
	ctx := adminauth.WithOperation(r.Context())
	generation, err := rbacsql.ProvisionAdmin(ctx, h.panel.setupUsesBuiltInAccess(), true,
		email, digest, auditAdminProvision(action))
	if errors.Is(err, rbacsql.ErrAdminSetupClosed) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		adminauth.LogSecurity(ctx, action, "failed")
		return h.adminSetupPage(r, "Administrator setup is temporarily unavailable.", http.StatusServiceUnavailable)
	}
	adminauth.LogSecurity(ctx, action, "succeeded")
	h.panel.publishAdminOwnerChange(context.WithoutCancel(ctx), h.config.TablePrefix, generation)
	r.Session().Invalidate()
	return web.Redirect(h.config.LoginURL).WithStatus(http.StatusSeeOther)
}

func auditAdminProvision(action string) func(context.Context, int64) error {
	return func(ctx context.Context, accountID int64) error {
		return adminauth.Audit(ctx, accountID, action, "succeeded")
	}
}

func (p *Panel) publishAdminOwnerChange(ctx context.Context, prefix string, generation uint64) {
	if generation == 0 {
		return
	}
	if runtime := p.accessRuntime(); runtime != nil {
		if err := runtime.cache.PublishChange(ctx, generation); err != nil {
			slog.WarnContext(ctx, "Flint owner change committed. The access catalog will refresh on schedule.")
		}
		return
	}
	bus, err := p.accessBus(ctx, prefix)
	if err != nil || rbaccache.Publish(ctx, bus, generation) != nil {
		slog.WarnContext(ctx, "Flint owner change committed. The access catalog will refresh on schedule.")
	}
}

func (p *Panel) adminProvisionCommands(prefix string) []laravel.Command {
	return []laravel.Command{
		adminauth.FirstAdminCommand(prefix, func(ctx context.Context, email, digest string) error {
			return p.provisionCLIAdmin(ctx, prefix, email, digest)
		}),
		&adminOwnerCommand{panel: p, prefix: prefix},
	}
}

func (p *Panel) provisionCLIAdmin(ctx context.Context, prefix, email, digest string) error {
	const createAction, setupAction = "admin.create.cli", "admin.setup.cli"
	ctx = adminauth.WithOperation(ctx)
	tryAdditional := func() (bool, error) {
		created, err := rbacsql.ProvisionAdditionalAdmin(ctx, email, digest, auditAdminProvision(createAction))
		if created && err == nil {
			adminauth.LogSecurity(ctx, createAction, "succeeded")
		}
		return created, err
	}
	if created, err := tryAdditional(); created || err != nil {
		return err
	}
	generation, err := rbacsql.ProvisionAdmin(ctx, p.setupUsesBuiltInAccess(), false,
		email, digest, auditAdminProvision(setupAction))
	if errors.Is(err, rbacsql.ErrAdminSetupClosed) {
		// Web setup or another CLI command may have created the owner in between.
		if created, retryErr := tryAdditional(); created || retryErr != nil {
			return retryErr
		}
	}
	if err != nil {
		return err
	}
	adminauth.LogSecurity(ctx, setupAction, "succeeded")
	p.publishAdminOwnerChange(context.WithoutCancel(ctx), prefix, generation)
	return nil
}

type adminOwnerCommand struct {
	panel  *Panel
	prefix string
}

func (*adminOwnerCommand) Name() string { return "flint:admin:owner" }
func (*adminOwnerCommand) Description() string {
	return "Grant the system superuser role to an existing Flint administrator."
}

func (*adminOwnerCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "The existing Flint administrator's email address", Required: true}}
}

func (cmd *adminOwnerCommand) Run(ctx context.Context, output *console.Console) error {
	email, valid := adminauth.NormalizeAdminEmail(output.Args[0])
	if !valid {
		return errors.New("enter a valid administrator email address")
	}
	const action = "admin.owner.grant"
	ctx = adminauth.WithOperation(panelstore.WithPrefix(ctx, cmd.prefix))
	generation, err := rbacsql.DesignateAdminOwner(ctx, cmd.panel.setupUsesBuiltInAccess(), email, auditAdminProvision(action))
	if err != nil {
		return err
	}
	adminauth.LogSecurity(ctx, action, "succeeded")
	cmd.panel.publishAdminOwnerChange(context.WithoutCancel(ctx), cmd.prefix, generation)
	output.Line("Granted the Flint superuser role.")
	return nil
}

package flint

import (
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

// independentAdmission applies the same panel admission to a verified account
// whether it arrived through password sign-in or an external callback.
func (h *panelHandler) independentAdmission(r *web.Request, id int64) error {
	principal := Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(id, 10)}
	r = withAccessPanel(r.WithContext(WithPrincipal(r.Context(), principal)), h.panel)
	if err := h.panelAdmission(r); err != nil {
		return err
	}
	_, err := h.panel.bindAccess(r.Context(), principal)
	return err
}

func (h *panelHandler) securityAccount(r *web.Request) (adminauth.Account, bool, error) {
	account, ok, err := independentAccount(r, h.config.AdminSecurity, h.config.AdminSSO)
	if !ok || err != nil {
		return account, false, err
	}
	if err := h.independentAdmission(r, account.ID); err != nil {
		return adminauth.Account{}, false, err
	}
	return account, true, nil
}

func adminAdmissionStatus(err error) int {
	switch {
	case errors.Is(err, ErrAccessUnavailable):
		return http.StatusServiceUnavailable
	case errors.Is(err, resource.ErrForbidden), errors.Is(err, ErrAccessDenied), errors.Is(err, auth.ErrUnauthenticated):
		return http.StatusForbidden
	default:
		return http.StatusServiceUnavailable
	}
}

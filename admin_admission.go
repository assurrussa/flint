package flint

import (
	"strconv"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
)

// independentAdmission applies the same panel admission to a verified account
// whether it arrived through password sign-in or an external callback.
func (h *panelHandler) independentAdmission(r *web.Request, id int64) error {
	_, err := h.bindIndependentAdmission(r, id)
	return err
}

func (h *panelHandler) bindIndependentAdmission(r *web.Request, id int64) (*web.Request, error) {
	principal := Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(id, 10)}
	r = withAccessPanel(r.WithContext(WithPrincipal(r.Context(), principal)), h.panel)
	if err := h.panelAdmission(r); err != nil {
		return r, err
	}
	ctx, err := h.panel.bindAccess(r.Context(), principal)
	return r.WithContext(ctx), err
}

func (h *panelHandler) securityAccount(r *web.Request) (*web.Request, adminauth.Account, bool, error) {
	account, ok, err := independentAccount(r, h.config.adminSecurity, h.config.adminSSO)
	if !ok || err != nil {
		return r, account, false, err
	}
	r, err = h.bindIndependentAdmission(r, account.ID)
	if err != nil {
		return r, adminauth.Account{}, false, err
	}
	return r, account, true, nil
}

func adminAdmissionStatus(err error) int { return panelweb.AdmissionStatus(err) }

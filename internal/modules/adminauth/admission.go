package adminauth

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
)

// independentAdmission applies the same panel admission to a verified account
// whether it arrived through password sign-in or an external callback.
func (h *Handler) independentAdmission(r *web.Request, id int64) error {
	_, err := h.host.BindAdmission(r, id)
	return err
}

func (h *Handler) securityAccount(r *web.Request) (*web.Request, adminauth.Account, bool, error) {
	account, ok, err := independentAccount(r, h.config.Security, h.config.Providers)
	if !ok || err != nil {
		return r, account, false, err
	}
	r, err = h.host.BindAdmission(r, account.ID)
	if err != nil {
		return r, adminauth.Account{}, false, err
	}
	return r, account, true, nil
}

func adminAdmissionStatus(err error) int { return panelweb.AdmissionStatus(err) }

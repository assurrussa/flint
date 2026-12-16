package adminauth

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/modules/profile"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
)

func ProfileModule(cfg Config) panelweb.Module {
	options := profile.Options{
		Identity: independentProfile, LogoutURL: panelweb.URL(cfg.BasePath, panelweb.AdminLogoutPath),
		Editor: cfg.Profile,
	}
	if cfg.Profile == nil {
		options.UpdateName = updateIndependentProfile
		return profile.New(options)
	}
	return profile.NewIndependent(options, func(r *web.Request) (adminauth.Account, error) {
		account, err := profileAccount(r)
		if err != nil {
			return adminauth.Account{}, err
		}
		version, ok := r.Session().Value[int64](adminVersionKey)
		if !ok || account.SecurityVersion != version {
			return adminauth.Account{}, adminauth.ErrInvalid
		}
		return account, nil
	})
}

type profileDecision interface {
	IsSuperuser() bool
	ProfileRoles() []rbac.RoleAssignment
}

func independentProfile(r *web.Request) (profile.Identity, error) {
	account, err := profileAccount(r)
	if err != nil {
		return profile.Identity{}, err
	}
	identity := profile.Identity{Name: account.DisplayName, Email: account.Email}
	if identity.Name == "" {
		identity.Name = account.Email
	}
	if decision, ok := accesscheck.From(r.Context()).(profileDecision); ok {
		if decision.IsSuperuser() {
			identity.Role = Text(panelweb.NoticeLocale(r), "Owner")
		}
		for _, role := range decision.ProfileRoles() {
			entry := profile.Role{Name: role.Name}
			if !role.Scope.Global() {
				entry.Scope = role.Scope.Kind + " / " + role.Scope.ID
			}
			identity.Roles = append(identity.Roles, entry)
		}
	}
	return identity, nil
}

func profileAccount(r *web.Request) (adminauth.Account, error) {
	userID, _ := r.Session().Value[string](session.UserIDKey)
	id, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		return adminauth.Account{}, err
	}
	return adminauth.Find(r.Context(), id)
}

func updateIndependentProfile(r *web.Request) *web.Response {
	var form struct {
		Name string `json:"name"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	name := strings.TrimSpace(form.Name)
	if !appearance.ValidDisplayName(name) {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	account, err := profileAccount(r)
	if err != nil {
		return web.Fail(err)
	}
	version, _ := r.Session().Value[int64](adminVersionKey)
	if account.SecurityVersion != version {
		return web.Abort(http.StatusForbidden)
	}
	target := panelweb.URL(panelweb.BasePath(r.Context()), panelweb.ProfilePath)
	if name == account.DisplayName {
		return Redirect(target)
	}
	if err := adminauth.UpdateDisplayName(r.Context(), account, name); errors.Is(err, adminauth.ErrInvalid) {
		return web.Abort(http.StatusConflict)
	} else if err != nil {
		return web.Fail(err)
	}
	panelweb.FlashNotice(r, panelweb.Notice(r, "success", panelweb.DisplayNameUpdated))
	return Redirect(target)
}

package flint

import (
	"log/slog"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/invitations"
	"github.com/assurrussa/flint/internal/panelweb"
)

const invitationSettingsPage = "Flint/Settings/AdminInvitations"

type invitationListRow struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type invitationSettingsScreen struct {
	Recovery    bool                `json:"recovery"`
	Action      string              `json:"action"`
	RowAction   string              `json:"rowAction"`
	Back        string              `json:"back"`
	BackLabel   string              `json:"backLabel"`
	Rows        []invitationListRow `json:"rows"`
	Unavailable bool                `json:"unavailable"`
}

func (i *invitationPanel) resendCandidates(r *web.Request) ([]invitations.RecoveryCandidate, error) {
	rows, err := i.service.ResendCandidates(r.Context())
	if err != nil {
		slog.WarnContext(r.Context(), "Flint invitation resend list unavailable")
	}
	return rows, err
}

func (i *invitationPanel) settingsPage(
	r *web.Request, path, message string, rows []invitations.RecoveryCandidate, unavailable bool,
) *web.Response {
	base := i.panel.config.BasePath
	back, backLabel := i.settingsBack(r, path)
	screen := invitationSettingsScreen{
		Recovery: path == adminInvitationRecovery, Action: panelweb.URL(base, path),
		Back: back, BackLabel: backLabel, Unavailable: unavailable,
		Rows: make([]invitationListRow, 0, len(rows)),
	}
	screen.RowAction = panelweb.URL(base, adminInvitationResend)
	if screen.Recovery {
		screen.RowAction = screen.Action
	}
	for _, row := range rows {
		screen.Rows = append(screen.Rows, invitationListRow{ID: row.ID, Email: row.Email})
	}
	if message != "" {
		inertia.Flash(r, "invitationFeedback", message)
	}
	items, _ := panelweb.RequestSettings(r)
	return inertia.Render(invitationSettingsPage, inertia.Props{"invitationSettings": screen, settingsItemsProp: items}).
		WithHeader("Cache-Control", "private, no-store").WithHeader("Referrer-Policy", "no-referrer")
}

// settingsBack uses a panel destination, never the Referer or a query parameter.
func (i *invitationPanel) settingsBack(r *web.Request, path string) (href, label string) {
	if path == adminInvitationSettings && i.issueParent == accessAdministratorsID &&
		i.panel.CanManageAccess(r.Context()) == nil {
		return PanelURL(r, accessAdministratorsPath), "Back to administrators"
	}
	return settingsReturn(r, path)
}

func isInvitationInertia(r *web.Request) bool { return r.Header.Get("X-Inertia") == "true" }

func (i *invitationPanel) settingsFeedback(r *web.Request, path, message string) *web.Response {
	inertia.Flash(r, "invitationFeedback", message)
	return web.Redirect(panelweb.URL(i.panel.config.BasePath, path)).WithStatus(http.StatusSeeOther)
}

func (i *invitationPanel) issueRejection(r *web.Request, message string, status int) *web.Response {
	if isInvitationInertia(r) {
		return i.settingsFeedback(r, adminInvitationSettings, message)
	}
	return web.Abort(status)
}

func (i *invitationPanel) recoveryRejection(r *web.Request, status int) *web.Response {
	if isInvitationInertia(r) {
		return i.settingsFeedback(r, adminInvitationRecovery, "This invitation is no longer available for recovery.")
	}
	return web.Abort(status)
}

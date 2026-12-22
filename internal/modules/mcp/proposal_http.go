package mcp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	mcpProposalsPath    = "/mcp/proposals"
	mcpProposalPath     = mcpProposalsPath + "/{id}"
	proposalPage        = "Flint/MCP/Proposals"
	proposalDestination = "flint.mcp.proposals"
	proposalProp        = "mcpProposals"
)

func (s *Service) proposalRoutes(mod *panelweb.Module, identity func(*web.Request) error) {
	parent := mcpDestination
	if !s.localProposals {
		parent = remoteDestination
	}
	list := panelweb.Route{
		Method: http.MethodGet, Path: mcpProposalsPath, Page: proposalPage,
		Permission: MCPPropose, Authorize: identity, Handler: s.listProposals,
	}
	detail := panelweb.Route{
		Method: http.MethodGet, Path: mcpProposalPath, Page: proposalPage,
		Permission: MCPPropose, Authorize: identity, Handler: s.showProposal,
	}
	decision := func(suffix, status string) panelweb.Route {
		return panelweb.Route{
			Method: http.MethodPost, Path: mcpProposalPath + suffix, Permission: MCPPropose, Authorize: identity,
			Destination: proposalDestination, Handler: func(r *web.Request) *web.Response { return s.decideProposal(r, status) },
		}
	}
	mod.Routes = append(mod.Routes, list.WithNavigation(panelweb.Navigation{
		ID: proposalDestination, Parent: parent, Hidden: true,
		Title: "MCP proposals", Titles: map[string]string{"ru": "Предложения MCP"},
	}),
		detail.WithNavigation(panelweb.Navigation{
			ID: "flint.mcp.proposal", Parent: proposalDestination, Hidden: true,
			Title: "Review proposal", Titles: map[string]string{"ru": "Проверка предложения"},
		}),
		decision("/apply", proposalApplied), decision("/reject", proposalRejected))
}

type proposalScreen struct {
	BackLabel   string            `json:"backLabel"`
	Items       []proposalSummary `json:"items"`
	ReviewURL   string            `json:"reviewUrl,omitempty"`
	PreviousURL string            `json:"previousUrl,omitempty"`
	NextURL     string            `json:"nextUrl,omitempty"`
	Back        string            `json:"back"`
}

type proposalSummary struct {
	SourceKind string             `json:"sourceKind"`
	SourceName string             `json:"sourceName"`
	ClientID   string             `json:"clientId,omitempty"`
	ProposalID string             `json:"proposalId"`
	Operation  resource.Operation `json:"operation"`
	Resource   string             `json:"resource"`
	ID         string             `json:"id,omitempty"`
	KeyName    string             `json:"keyName"`
	CreatedAt  time.Time          `json:"createdAt"`
	ExpiresAt  time.Time          `json:"expiresAt"`
	Status     string             `json:"status"`
	ReviewPath string             `json:"reviewPath"`
}

type proposalReview struct {
	proposalSummary
	Title     string           `json:"title"`
	Changes   []ProposalChange `json:"changes"`
	Proof     string           `json:"proof,omitempty"`
	ApplyURL  string           `json:"applyUrl,omitempty"`
	RejectURL string           `json:"rejectUrl,omitempty"`
}

// Never restore the key's principal or partition into a browser request.
type proposalViewer struct {
	service    *Service
	account    adminauth.Account
	generation uint64
	partition  string
	bindings   map[string]string
}

func (s *Service) viewer(r *web.Request) (context.Context, proposalViewer, error) {
	var viewer proposalViewer
	account, err := mcpAccountFor(r)
	if err != nil {
		return nil, viewer, err
	}
	actor := (mcpKey{AccountID: account.ID}).actor()
	ctx, generation, err := s.host.Authorize(panelstore.OperationWriter(r.Context()), actor)
	if err != nil {
		return nil, viewer, err
	}
	if err = s.proposalPermission(ctx); err != nil {
		return nil, viewer, err
	}
	partition, err := s.partition(ctx, actor)
	if err != nil {
		return nil, viewer, err
	}
	return ctx, proposalViewer{s, account, generation, partition, make(map[string]string)}, nil
}

func (v proposalViewer) rows(ctx context.Context) *db.Query {
	owner := panel.OperationHash(strconv.FormatInt(v.account.ID, 10), v.partition)
	return v.service.activeProposalRows(ctx, v.account.ID, v.account.SecurityVersion).
		WhereEq(proposalOwner, owner).WhereNe(proposalStatus, proposalUnchanged).
		WhereGt(proposalPurge, date.Now(ctx).UnixMilli())
}

func (v proposalViewer) open(ctx context.Context, row mcpProposalRow) (*mcpCall, error) {
	if row.SourceKind == sourceRemote {
		return v.openRemote(ctx, row)
	}
	if !v.service.localProposals || !row.belongsTo(mcpSource{kind: sourceKey, id: row.KeyID}) {
		return nil, resource.ErrNotFound
	}
	key, err := mcpKeys(ctx).WhereEq("id", row.KeyID).WhereEq(mcpAccount, v.account.ID).First[mcpKey](ctx)
	if db.IsNotFound(err) {
		return nil, resource.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if key.SecurityVersion != v.account.SecurityVersion {
		return nil, resource.ErrNotFound
	}
	key, grant, err := v.service.verifyStoredKey(ctx, key)
	if errors.Is(err, auth.ErrUnauthenticated) || err == nil && grant.Partition != v.partition {
		return nil, resource.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &mcpCall{service: v.service, key: key, grant: grant, generation: v.generation}, nil
}

// Browser review authenticates the current employee independently. Only the
// stored deadline survives the originating request, never its bearer token.
func (v proposalViewer) openRemote(ctx context.Context, proposal mcpProposalRow) (*mcpCall, error) {
	s := v.service
	if !s.remoteProposals || !proposal.belongsTo(mcpSource{kind: sourceRemote, id: proposal.SourceID}) {
		return nil, resource.ErrNotFound
	}
	if err := s.remotePermission(ctx); err != nil {
		return nil, err
	}
	row, err := remoteGrants(ctx).WhereEq("id", proposal.SourceID).WhereEq(mcpAccount, v.account.ID).First[mcpRemoteRow](ctx)
	if db.IsNotFound(err) {
		return nil, resource.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.SecurityVersion != v.account.SecurityVersion || row.ClientKey != s.remote.clientKey(row.ClientID) {
		return nil, resource.ErrNotFound
	}
	grant, err := s.remoteProjection(ctx, row)
	if err != nil {
		return nil, err
	}
	if grant.Partition != v.partition {
		return nil, resource.ErrNotFound
	}
	session := &mcpRemoteSession{row: row, generation: v.generation, browser: true, propose: true}
	call := &mcpCall{service: s, remote: session, grant: grant, generation: v.generation}
	if err = call.finishRemote(ctx); err != nil {
		return nil, err
	}
	return call, nil
}

func (v proposalViewer) lookup(ctx context.Context, id string) (mcpProposalRow, *mcpCall, error) {
	if !validProposalID(id) {
		return mcpProposalRow{}, nil, resource.ErrNotFound
	}
	row, err := findProposal(ctx, v.rows(ctx).WhereEq("id", id))
	if err != nil {
		return row, nil, err
	}
	call, err := v.open(ctx, row)
	return row, call, err
}

func (call *mcpCall) summary(ctx context.Context, row mcpProposalRow) (proposalReview, error) {
	data, title, err := call.review(ctx, row)
	if err != nil {
		return proposalReview{}, err
	}
	status, err := call.currentStatus(ctx, row, data.Resource)
	if err != nil {
		return proposalReview{}, err
	}
	if err = call.finish(ctx); err != nil {
		return proposalReview{}, err
	}
	id := data.Candidate.ID
	if row.ResultID != "" && !data.Queued {
		id = row.ResultID
	}
	src := call.source()
	summary := proposalSummary{
		SourceKind: src.kind, SourceName: src.name, ClientID: src.clientID,
		ProposalID: row.ID, Operation: data.Candidate.Operation, Resource: data.Resource, ID: id, KeyName: call.key.Name,
		CreatedAt: time.UnixMilli(row.CreatedAt).UTC(), ExpiresAt: time.UnixMilli(row.ExpiresAt).UTC(),
		Status: status, ReviewPath: call.service.host.URL(mcpProposalsPath + "/" + row.ID),
	}
	return proposalReview{proposalSummary: summary, Title: title, Changes: data.changes()}, nil
}

func (s *Service) listProposals(r *web.Request) *web.Response {
	ctx, viewer, err := s.viewer(r)
	if err != nil {
		return mcpError(r, err)
	}
	page := r.Page(25)
	page.URL = &url.URL{Path: requestURL(r, mcpProposalsPath)}
	rows, err := viewer.rows(ctx).OrderByDesc("created_at").OrderByDesc("id").SimplePaginate[mcpProposalRow](ctx, page)
	if err != nil {
		return mcpError(r, err)
	}
	screen := proposalScreen{
		Items: []proposalSummary{}, PreviousURL: rows.PreviousPageURL(), NextURL: rows.NextPageURL(),
		Back: requestURL(r, mcpSettings), BackLabel: "MCP keys",
	}
	if !s.localProposals {
		screen.Back, screen.BackLabel = requestURL(r, remoteSettingsPath), "MCP clients"
	}
	visible := make([]string, 0, len(rows.Items()))
	for _, row := range rows.Items() {
		summary, e := viewer.item(ctx, row)
		if accesscheck.IsPolicyDenial(e) || errors.Is(e, resource.ErrNotFound) {
			continue
		}
		if e != nil {
			return mcpError(r, e)
		}
		visible = append(visible, row.ID)
		screen.Items = append(screen.Items, summary)
	}
	if err = viewer.finishList(ctx, visible); err != nil {
		return mcpError(r, err)
	}
	return inertia.Render(proposalPage, inertia.Props{proposalProp: screen})
}

// A later row may be slow. Check every source in the buffered result in one
// writer observation before releasing any of the summaries.
func (v proposalViewer) finishList(ctx context.Context, visible []string) error {
	if len(visible) == 0 {
		return nil
	}
	actor := (mcpKey{AccountID: v.account.ID}).actor()
	if err := v.service.checkPartition(ctx, actor, v.partition); err != nil {
		return err
	}
	if len(v.bindings) != 0 {
		sub, err := v.service.remote.ResolveAccount(ctx, actor)
		if err != nil || !validMCPLabel(sub, 4096) {
			return resource.ErrForbidden
		}
		for key, identity := range v.bindings {
			if panel.OperationHash(key, sub) != identity {
				return resource.ErrForbidden
			}
		}
	}
	accounts := db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).
		WhereEq("id", v.account.ID).WhereEq(remoteSecurityVersion, v.account.SecurityVersion).WhereNull("deleted_at")
	generations := db.Table(panelstore.Table(ctx, panelstore.AccessGeneration)).
		WhereEq("singleton_id", 1).WhereEq("generation", v.generation)
	count, err := v.rows(ctx).WhereIn("id", visible).WhereExists(accounts).WhereExists(generations).Count(ctx)
	if err != nil {
		return err
	}
	if count != len(visible) {
		return resource.ErrForbidden
	}
	return ctx.Err()
}

func (v proposalViewer) item(ctx context.Context, row mcpProposalRow) (proposalSummary, error) {
	call, err := v.open(ctx, row)
	if err != nil {
		return proposalSummary{}, err
	}
	review, err := call.summary(ctx, row)
	if err == nil && call.remote != nil {
		r := call.remote.row
		v.bindings[r.ClientKey] = r.IdentityKey
	}
	return review.proposalSummary, err
}

func (s *Service) showProposal(r *web.Request) *web.Response {
	ctx, viewer, err := s.viewer(r)
	if err != nil {
		return mcpError(r, err)
	}
	row, call, err := viewer.lookup(ctx, r.PathValue("id"))
	if err != nil {
		return mcpError(r, err)
	}
	review, err := call.summary(ctx, row)
	if err != nil {
		return mcpError(r, err)
	}
	if !r.ExpectsJSON() || r.Header.Get("X-Inertia") != "" {
		return inertia.Render(proposalPage, inertia.Props{proposalProp: proposalScreen{
			Items: []proposalSummary{}, ReviewURL: review.ReviewPath, Back: requestURL(r, mcpProposalsPath), BackLabel: "MCP proposals",
		}})
	}
	for i, change := range review.Changes {
		if label := change.Labels[panelweb.NoticeLocale(r)]; label != "" {
			review.Changes[i].Label = label
		}
		review.Changes[i].Labels = nil
	}
	if review.Status == proposalPending {
		review.Proof, err = row.proof(r)
		if err != nil {
			return mcpError(r, err)
		}
		review.ApplyURL, review.RejectURL = review.ReviewPath+"/apply", review.ReviewPath+"/reject"
	}
	return web.JSON(review).WithHeader("Cache-Control", "private, no-store")
}

// The proof binds a browser session to the exact encrypted snapshot. Changing
// the proposal or rotating the session invalidates a previously viewed card.
func (row mcpProposalRow) proof(r *web.Request) (string, error) {
	enc, err := crypt.From(r)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, enc.Keys()[0])
	version, source := "flint/mcp/review/v1", row.KeyID
	if row.SourceKind == sourceRemote {
		version, source = "flint/mcp/review/remote/v1", row.SourceID
	}
	_, _ = mac.Write([]byte(panel.OperationHash(version, r.Session().ID(), row.ID, source, row.OwnerHash,
		row.Payload, strconv.FormatInt(row.ExpiresAt, 10))))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (s *Service) decideProposal(r *web.Request, status string) *web.Response {
	if _, failure := mcpRequest(r); failure != nil {
		return failure
	}
	input, failure := panelweb.ReadJSON[struct {
		Proof string `json:"proof"`
	}](r)
	if failure != nil {
		return failure
	}
	ctx, viewer, err := s.viewer(r)
	if err != nil {
		return mcpError(r, err)
	}
	row, call, err := viewer.lookup(ctx, r.PathValue("id"))
	if err != nil {
		return mcpError(r, err)
	}
	proof, err := row.proof(r)
	if err != nil {
		return mcpError(r, err)
	}
	if !hmac.Equal([]byte(input.Proof), []byte(proof)) {
		return web.Abort(http.StatusForbidden)
	}
	result, err := call.decide(ctx, row, status)
	if err != nil {
		return proposalError(r, err)
	}
	if result.Status != status && (status != proposalApplied || result.Status != proposalQueued) {
		return web.JSON(result).WithStatus(http.StatusConflict)
	}
	return web.JSON(result)
}

func proposalError(r *web.Request, err error) *web.Response {
	if _, ok := errors.AsType[*resource.ValidationError](err); ok || errors.Is(err, ErrMCPConflict) || db.IsUniqueViolation(err) {
		return panelweb.ResponseError(r, http.StatusConflict, "The proposal could not be applied. Review the current record.")
	}
	return mcpError(r, err)
}

func (call *mcpCall) decide(ctx context.Context, viewed mcpProposalRow, want string) (ProposalStatus, error) {
	s := call.service
	// Only this browser path can enable business writes on a fresh decision.
	ctx, err := s.host.EnableProposalWrite(ctx, mcpActor(call.source().account))
	if err != nil {
		return ProposalStatus{}, err
	}
	var result ProposalStatus
	err = db.Transaction(ctx, func(tx context.Context) error {
		if e := call.lock(tx); e != nil {
			return e
		}
		row, e := findProposal(tx, proposalRows(tx).WhereEq("id", viewed.ID).LockForUpdate())
		if e != nil {
			return e
		}
		if row.Payload != viewed.Payload || row.ExpiresAt != viewed.ExpiresAt {
			return resource.ErrForbidden
		}
		if e = call.checkLocked(tx); e != nil {
			return e
		}
		data, _, e := call.review(tx, row)
		if e != nil {
			return e
		}
		if row.Status == proposalPending {
			if e = call.transition(tx, &row, data, want); e != nil {
				return e
			}
		}
		result = ProposalStatus{row.ID, row.Status}
		return nil
	})
	return result, err
}

func (call *mcpCall) transition(ctx context.Context, row *mcpProposalRow, data mcpProposalData, want string) error {
	finish := func(status, id string) error { return row.decide(ctx, status, id, call.source().account) }
	if row.status(ctx) == proposalExpired {
		return finish(proposalExpired, "")
	}
	if want == proposalRejected {
		return finish(proposalRejected, "")
	}
	before := func(ctx context.Context) error {
		if err := call.checkLocked(ctx); err != nil {
			return err
		}
		if _, err := call.permitted(ctx, data.Resource, data.Candidate.Operation); err != nil {
			return err
		}
		if len(data.Fields) > 0 {
			direct, err := call.authorizeCommand(ctx, data)
			if err != nil {
				return err
			}
			if data.Direct && !direct {
				return resource.ErrForbidden
			}
		}
		if row.status(ctx) != proposalPending {
			return errProposalDeadline
		}
		return nil
	}
	if data.Queued {
		if err := before(ctx); err != nil {
			return err
		}
		id, err := call.service.host.QueueMCP(ctx, row.ID, data.Resource, 1+len(data.Batch))
		if err != nil {
			return err
		}
		return finish(proposalQueued, id)
	}
	id, err := call.applyCommand(ctx, row, data, before)
	switch {
	case errors.Is(err, errProposalDeadline):
		return finish(proposalExpired, "")
	case errors.Is(err, laravelmodel.ErrProposalStale):
		return finish(proposalStale, "")
	case err != nil:
		return err
	}
	if err = call.checkLocked(ctx); err != nil {
		return err
	}
	return finish(proposalApplied, id)
}

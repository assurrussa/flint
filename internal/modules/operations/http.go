package operations

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	operationDetail = operationsPath + "/{id}"
	commandHeader   = "Idempotency-Key"
)

func Bind(m panelweb.Module, host Host, resources map[string]laravelmodel.Compiled) (panelweb.Module, *Service, error) {
	pkg, ok := m.Package.(Package)
	if !ok {
		return m, nil, errors.New("flint: invalid background operations package")
	}
	if _, conflict := resources["operations"]; conflict {
		return m, nil, errors.New("flint: background operations reserve /operations")
	}
	if !host.HasAuthPolicy() {
		return m, nil, errors.New("flint: background operations require Config.Authorize or Access")
	}
	p := &Service{cfg: pkg.cfg, host: host, resources: resources}
	pkg.service = p
	m.Package = pkg
	m = panelweb.CloneModule(m)
	share := m.Share
	m.Share = func(r *web.Request, state *panelweb.PanelState) error {
		if err := p.shareOperations(r, state); err != nil {
			return err
		}
		if share != nil {
			return share(r, state)
		}
		return nil
	}
	m.Slots = append(m.Slots, panelweb.Slot{ID: ModuleID, Position: panelweb.SlotHeader, Order: 5})
	m.Routes = append(m.Routes, p.operationRoutes()...)
	for _, key := range slices.Sorted(maps.Keys(resources)) {
		model := resources[key]
		if exp, ok := model.(laravelmodel.Exportable); ok && exp.CanQueueExport() {
			m.Routes = append(m.Routes, panelweb.Route{
				Method: http.MethodPost, Path: "/" + key + "/export/queue", Handler: p.exportCommand(key),
			})
		}
		if imp, ok := model.(laravelmodel.Importable); ok && imp.CanQueueImport() {
			limit := imp.ImportMaxBytes()
			m.Routes = append(m.Routes, panelweb.UploadRoute("/"+key+"/import/preview/queue", p.previewCommand(key, limit), limit))
		}
	}
	return m, p, nil
}

func (p *Service) operationRoutes() []panelweb.Route {
	return []panelweb.Route{
		(panelweb.Route{
			Method: http.MethodGet, Path: operationsPath, Page: operationsPage, Handler: p.operationsIndex,
			Authorize: func(r *web.Request) error { _, err := p.operationOwner(r.Context()); return err },
		}).
			WithNavigation(panelweb.Navigation{
				ID:    ModuleID,
				Title: "My operations", Titles: map[string]string{"ru": "Мои операции"}, Hidden: true,
			}),
		panelweb.FileRoute(operationDetail, p.singleOperation, false),
		panelweb.FileRoute(operationDetail+"/download", p.downloadOperation, false),
		panelweb.FileRoute(operationDetail+"/preview", p.previewResult, false),
		panelweb.FileRoute(operationDetail+"/report", p.reportResult, false),
		{Method: http.MethodPost, Path: operationDetail + "/stop", Handler: p.stopMCP},
		{Method: http.MethodPost, Path: operationDetail + "/read", Handler: p.markOperation},
		{Method: http.MethodPost, Path: operationDetail + "/dismiss", Handler: p.dismissOperation},
		{Method: http.MethodPost, Path: operationDetail + "/remap", Handler: p.remapCommand},
		{Method: http.MethodPost, Path: operationDetail + "/apply", Handler: p.applyCommand},
	}
}

func (p *Service) shareOperations(r *web.Request, state *panelweb.PanelState) error {
	owner, err := p.operationOwner(r.Context())
	if panelweb.UnavailableOwner(err) || err != nil && p.cfg.Scope != nil {
		return nil
	}
	if err != nil {
		return err
	}
	active, unread, err := operationCounts(panelstore.OperationWriter(r.Context()), owner)
	if err != nil {
		return err
	}
	state.Props[panelweb.OperationCenterProp] = inertia.Props{opURL: p.host.URL(operationsPath), "active": active, "unread": unread}
	return nil
}

type operationView struct {
	StopURL string `json:"stopUrl,omitempty"`
	Operation
	Title       string            `json:"title,omitempty"`
	Titles      map[string]string `json:"titles,omitempty"`
	ReadURL     string            `json:"readUrl"`
	DismissURL  string            `json:"dismissUrl,omitempty"`
	DownloadURL string            `json:"downloadUrl,omitempty"`
	PreviewURL  string            `json:"previewUrl,omitempty"`
	RemapURL    string            `json:"remapUrl,omitempty"`
	ApplyURL    string            `json:"applyUrl,omitempty"`
	ReportURL   string            `json:"reportUrl,omitempty"`
}

func (p *Service) operationView(op Operation) operationView {
	base := p.host.URL(operationsPath + "/" + op.ID)
	v := operationView{Operation: op, ReadURL: base + "/read"}
	if op.Kind == mcpKind && (op.Status == OperationQueued || op.Status == OperationRunning) {
		v.StopURL = base + "/stop"
	}
	if dismissibleOperation(op.Status) {
		v.DismissURL = base + "/dismiss"
	}
	model := p.resources[op.Resource]
	if model == nil {
		return v
	}
	def := model.Definition()
	v.Title, v.Titles = def.Title, def.Titles
	if op.Status != OperationReady || op.Code == appliedUnavailable {
		return v
	}
	switch op.Kind {
	case exportKind:
		if exp, ok := model.(laravelmodel.Exportable); ok && exp.CanQueueExport() {
			v.DownloadURL = base + "/download"
		}
	case previewKind:
		if imp, ok := model.(laravelmodel.Importable); ok && imp.CanQueueImport() {
			v.PreviewURL = base + "/preview"
			if op.Superseded {
				return v
			}
			v.RemapURL = base + "/remap"
			if imp.CanApplyImport() {
				v.ApplyURL = base + "/apply"
			}
		}
	case applyKind:
		if imp, ok := model.(laravelmodel.Importable); ok && imp.CanQueueImport() && imp.CanApplyImport() {
			v.ReportURL = base + "/report"
		}
	}
	return v
}

func (p *Service) operationsIndex(r *web.Request) *web.Response {
	page, err := p.ListOperations(r.Context(), OperationQuery{After: r.URL.Query().Get("after")})
	if err != nil {
		return operationError(err)
	}
	items := make([]operationView, len(page.Items))
	for i, op := range page.Items {
		items[i] = p.operationView(op)
	}
	url := p.host.URL(operationsPath)
	data := inertia.Props{"items": items, opURL: url, "active": page.Active, "unread": page.Unread}
	if page.Next != "" {
		data["next"] = url + "?list=1&after=" + page.Next
	}
	if r.URL.Query().Get("list") == "1" {
		return operationJSON(data)
	}
	return inertia.Render(operationsPage, inertia.Props{"operations": data})
}

func (p *Service) singleOperation(r *web.Request) *web.Response {
	op, err := p.ReadOperation(r.Context(), r.PathValue("id"))
	if err != nil {
		return operationError(err)
	}
	return operationJSON(p.operationView(op))
}

func (p *Service) markOperation(r *web.Request) *web.Response {
	if err := p.MarkOperationRead(r.Context(), r.PathValue("id")); err != nil {
		return operationError(err)
	}
	return p.singleOperation(r)
}

func (p *Service) dismissOperation(r *web.Request) *web.Response {
	if err := p.DismissOperation(r.Context(), r.PathValue("id")); err != nil {
		return operationError(err)
	}
	return operationJSON(map[string]bool{"dismissed": true})
}

func (p *Service) downloadOperation(r *web.Request) *web.Response {
	file, err := p.OpenExport(r.Context(), r.PathValue("id"))
	if err != nil {
		return p.downloadError(r, err)
	}
	return streamOperation(r, file)
}

func (p *Service) downloadError(r *web.Request, err error) *web.Response {
	if !r.ExpectsJSON() &&
		(errors.Is(err, ErrExportStale) || errors.Is(err, ErrOperationExpired) || panelweb.UnavailableOwner(err)) {
		message := "The file is no longer available. Request a new export."
		if panelweb.NoticeLocale(r) == "ru" {
			message = "Файл больше недоступен. Запросите новый экспорт."
		}
		if panelweb.FlashNotice(r, panelweb.Notice(r, "warning", message)) {
			return web.Redirect(p.host.URL(operationsPath)).WithStatus(http.StatusSeeOther)
		}
	}
	return operationError(err)
}

func streamOperation(r *web.Request, file *ExportDownload) *web.Response {
	r.AfterResponse(func() { _ = file.Close() })
	return web.StreamDownload(file.Name, func(dst io.Writer) error { _, err := io.Copy(dst, file); return err }).
		WithHeader("Content-Type", file.ContentType).WithHeader("Cache-Control", "private, no-store").
		WithHeader("Content-Length", strconv.FormatInt(file.Size, 10)).
		WithHeader("X-Content-Type-Options", "nosniff")
}

func (p *Service) exportCommand(key string) web.Handler {
	return func(r *web.Request) *web.Response {
		req, err := admincrud.ExportRequest(r)
		if err != nil {
			return operationError(err)
		}
		return acceptedOperation(p.queueExport(r.Context(), key, QueueExportRequest{
			Request: req, IdempotencyKey: r.Header.Get(commandHeader),
		}, r.PostForm.Get("exportContext"), true))
	}
}

func (p *Service) previewCommand(key string, limit int64) web.Handler {
	return func(r *web.Request) *web.Response {
		var op Operation
		_, err := admincrud.ReadImport(r, limit, func(req importing.Request) (ImportPreview, error) {
			var err error
			op, err = p.queuePreview(r.Context(), key, QueueImportPreviewRequest{
				Request: req, IdempotencyKey: r.Header.Get(commandHeader),
			}, true)
			return ImportPreview{}, err
		})
		return acceptedOperation(op, err)
	}
}

func (p *Service) remapCommand(r *web.Request) *web.Response {
	var body struct {
		Mapping map[string]int `json:"mapping"`
	}
	if !r.IsJSON() || r.JSONInto(&body) != nil || body.Mapping == nil {
		return operationError(importing.ErrInvalid)
	}
	return acceptedOperation(p.queuePreview(r.Context(), "", QueueImportPreviewRequest{
		IdempotencyKey: r.Header.Get(commandHeader),
		PreviewID:      r.PathValue("id"), Request: importing.Request{Mapping: body.Mapping},
	}, true))
}

func (p *Service) applyCommand(r *web.Request) *web.Response {
	var req struct {
		Confirmed bool `json:"confirmed"`
	}
	if !r.IsJSON() || r.JSONInto(&req) != nil || !req.Confirmed {
		return operationError(importing.ErrInvalid)
	}
	return acceptedOperation(p.queueImportApply(r.Context(), r.PathValue("id"), QueueImportApplyRequest{
		Confirmed: true, IdempotencyKey: r.Header.Get(commandHeader),
	}, true))
}

func (p *Service) previewResult(r *web.Request) *web.Response {
	out, err := p.ReadImportPreview(r.Context(), r.PathValue("id"))
	if err != nil {
		return operationError(err)
	}
	return operationJSON(out)
}

func (p *Service) reportResult(r *web.Request) *web.Response {
	out, err := p.ReadImportReport(r.Context(), r.PathValue("id"))
	if err != nil {
		return operationError(err)
	}
	return operationJSON(out)
}

func operationJSON(value any) *web.Response {
	return web.JSON(value).WithHeader("Cache-Control", "private, no-store")
}

func acceptedOperation(op Operation, err error) *web.Response {
	if err != nil {
		return operationError(err)
	}
	return operationJSON(op).WithStatus(http.StatusAccepted)
}

func operationError(err error) *web.Response {
	var status int
	code := operationFailure(err)
	switch {
	case errors.Is(err, rbac.ErrUnavailable):
		status = http.StatusServiceUnavailable
	case panelweb.UnavailableOwner(err):
		status = http.StatusForbidden
	case errors.Is(err, resource.ErrNotFound), errors.Is(err, panel.ErrOperationUnavailable):
		status = http.StatusNotFound
	case errors.Is(err, ErrOperationExpired):
		status, code = http.StatusGone, OperationExpired
	case errors.Is(err, ErrExportStale):
		status, code = http.StatusConflict, opStale
	case errors.Is(err, ErrOperationConflict), errors.Is(err, importing.ErrStale), errors.Is(err, ErrOperationPending),
		errors.Is(err, exporting.ErrSelectionChanged):
		status = http.StatusConflict
	case errors.Is(err, laravelmodel.ErrExportLimit), errors.Is(err, importing.ErrLimit):
		status = http.StatusRequestEntityTooLarge
	case errors.Is(err, importing.ErrInvalid), errors.Is(err, resource.ErrInvalidQuery):
		status = http.StatusUnprocessableEntity
	default:
		return web.Fail(err)
	}
	return operationJSON(map[string]string{opCode: code}).WithStatus(status)
}

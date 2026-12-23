package e2etest_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type inlineClip struct {
	ID        int64
	ProductID int64
	Product   *historyProduct `model:"belongs_to"`
	FileKey   string
}

func (inlineClip) TableName() string { return "inline_clips" }

type completedClip struct {
	resource.RichTextVideoUpload
	target  resource.UploadTarget
	commits int
}

func (v *completedClip) Resolve(_ context.Context, slot resource.UploadTarget, receipt string) (resource.CompletedUpload, error) {
	if slot != v.target || receipt != "ready" {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	return resource.CompletedUpload{Key: "clips/a.mp4", MediaType: "video/mp4", Size: 48}, nil
}

func (v *completedClip) CommitAttachment(
	ctx context.Context, _ resource.UploadTarget, _ string, create func(context.Context, string) (string, error),
) (string, error) {
	v.commits++
	return db.TransactionValue(ctx, func(tx context.Context) (string, error) { return create(tx, "a.mp4") })
}

func clipResources(revoked *bool) (*completedClip, flint.Module) {
	clip := &completedClip{target: resource.UploadTarget{Resource: "products", RecordID: "1", Field: "name"}}
	binding := resource.RichTextAttachmentUpload{
		Resource: "clips", ParentField: "product", FileField: "file", IDPrefix: "clip-", BackgroundCreate: true,
	}
	scope := func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] {
		return q.WhereEq("team", "north")
	}
	parent := flint.Model(flint.Resource[historyProduct]{
		Key: "products", Title: "Products", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{fields.RichText("name", "Body", fields.Editable(), fields.WithRichTextAttachmentResource(binding))},

		Scope: scope, Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
	},
	)

	target := flint.Model(flint.Resource[inlineClip]{
		Key: "clips", Title: "Clips", Concurrency: flint.Concurrency{LastWriteWins: true},
		Fields: []flint.Field{fields.File("file", "File", resource.Upload{
			Directory: "clips", Disk: "local", MaxBytes: 1024, MediaTypes: []string{"video/mp4"}, InlineVideo: clip,
		}, fields.Column("file_key"))},

		Scope: func(_ context.Context, q *model.Builder[inlineClip]) *model.Builder[inlineClip] { return q },
		Authorize: func(_ context.Context, op resource.Operation, _ *inlineClip) error {
			if *revoked && op == resource.Create {
				return resource.ErrForbidden
			}
			return nil
		},
		Relations: []flint.Relation[inlineClip]{
			flint.BelongsTo[inlineClip]("product", "Product", "product", scope,
				func(row historyProduct) string { return row.Team }, fields.Editable()),
		},
	},
	)
	return clip, flint.CRUD(parent, target)
}

func seedClips(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, sql := range []string{
		"CREATE TABLE history_products (id INTEGER PRIMARY KEY, revision INTEGER, price INTEGER, name TEXT, secret TEXT, team TEXT)",
		"INSERT INTO history_products VALUES(1,1,0,'','','north')",
		"CREATE TABLE inline_clips (id INTEGER PRIMARY KEY, product_id INTEGER, file_key TEXT)",
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCompleteRichTextUploadUsesCurrentAccess(t *testing.T) {
	t.Parallel()
	revoked := false
	clip, mod := clipResources(&revoked)
	p := flint.New(panelConfig(), mod)
	client := laraveltest.New(t, appearanceAppOptions(t, p, "clips_"))
	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "staff", Subject: "staff"})
	seedClips(t, ctx)
	if _, err := ext.Media(p).CompleteRichTextUpload(ctx, clip.target, "unrelated"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("wrong receipt: %v", err)
	}
	id, err := ext.Media(p).CompleteRichTextUpload(ctx, clip.target, "ready")
	if err != nil || id != "clip-1" {
		t.Fatalf("completion: %q %v", id, err)
	}
	revoked = true
	if _, err := ext.Media(p).CompleteRichTextUpload(ctx, clip.target, "ready"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked: %v", err)
	}
	row, err := model.Query[inlineClip]().Find(ctx, 1)
	if err != nil || row.ProductID != 1 || row.FileKey != "clips/a.mp4" || clip.commits != 1 {
		t.Fatalf("clip %+v, commits %d, error %v", row, clip.commits, err)
	}
	product, err := model.Query[historyProduct]().Find(ctx, 1)
	if err != nil || product.Name != "" || product.Revision != 1 {
		t.Fatalf("edited parent: %+v, %v", product, err)
	}
}

func TestResumableInlineSettingsAndReceiptScope(t *testing.T) {
	t.Parallel()
	revoked := false
	clip, mod := clipResources(&revoked)
	p := flint.New(panelConfig(), mod)
	client := laraveltest.New(t, appearanceAppOptions(t, p, "clips_"))
	ctx := flint.WithPrincipal(client.Context(), flint.Principal{Namespace: "staff", Subject: "staff"})
	seedClips(t, ctx)
	if _, err := db.Exec(ctx, "INSERT INTO history_products VALUES(2,1,0,'','','south'),(3,1,0,'','','north')"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		fields := ext.Media(p).ResumableFields()
		settings, err := ext.Media(p).AuthorizeUpload(ctx, clip.target)
		if err != nil || len(fields) != 1 || !fields[0].Inline || fields[0].Resource != clip.target.Resource ||
			fields[0].Field != clip.target.Field || !reflect.DeepEqual(fields[0].Settings, settings) ||
			settings.Mode != resource.TUS || settings.Resumable != clip ||
			len(settings.MediaTypes) != 1 || settings.MediaTypes[0] != "video/mp4" {
			t.Fatalf("declarations %+v, admission %+v, err %v", fields, settings, err)
		}
		fields[0].Settings.MediaTypes[0] = "invalid"
		if settings.MediaTypes[0] != "video/mp4" {
			t.Fatal("admission shares the declaration's media types")
		}
		settings.MediaTypes[0] = "changed"
	}
	other := clip.target
	other.RecordID = "3"
	if _, err := ext.Media(p).AuthorizeUpload(ctx, other); err != nil {
		t.Fatalf("other editable record: %v", err)
	}
	if _, err := ext.Media(p).CompleteRichTextUpload(ctx, other, "ready"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("receipt for a different record: %v", err)
	}
	for _, target := range []resource.UploadTarget{
		{Resource: "products", RecordID: "2", Field: "name"},
		{Resource: "products", RecordID: "1", Field: "price"},
	} {
		if _, err := ext.Media(p).AuthorizeUpload(ctx, target); !errors.Is(err, resource.ErrNotFound) {
			t.Errorf("admission for %+v: %v", target, err)
		}
		if _, err := ext.Media(p).CompleteRichTextUpload(ctx, target, "ready"); !errors.Is(err, resource.ErrNotFound) {
			t.Errorf("completion for %+v: %v", target, err)
		}
	}
	revoked = true
	if _, err := ext.Media(p).AuthorizeUpload(ctx, clip.target); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("revoked admission: %v", err)
	}
	if _, err := ext.Media(p).CompleteRichTextUpload(ctx, clip.target, "ready"); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("revoked completion: %v", err)
	}
	assertUnchangedClipParent(t, ctx, clip)
}

func TestRichTextCompletionRechecksGeneration(t *testing.T) {
	t.Parallel()
	actor := flint.Principal{Namespace: "staff", Subject: "staff"}
	source := new(previewSwitchingSource)
	snap := access.Snapshot{Generation: 1, Members: []flint.Principal{actor}, Roles: []access.Role{
		{ID: "editor", Name: "Editor", Permissions: []string{
			flint.ResourcePermission("products", resource.List), flint.ResourcePermission("products", resource.Update),
			flint.ResourcePermission("clips", resource.List), flint.ResourcePermission("clips", resource.Create),
		}},
	}, Assignments: []access.Assignment{{Principal: actor, RoleID: "editor"}}}
	source.current.Store(&snap)
	clip, mod := clipResources(new(bool))
	p := flint.New(flint.Config{Authorize: func(context.Context, flint.Principal) error { return nil }},
		access.Module(access.Config{Headless: true, Source: source, RefreshInterval: time.Hour}), mod)
	client := laraveltest.New(t, appearanceAppOptions(t, p, "clips_"))
	ctx := flint.WithPrincipal(client.Context(), actor)
	seedClips(t, ctx)
	if err := p.Access().Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
	waitForAccess(t, p)
	fields := ext.Media(p).ResumableFields()
	if len(fields) != 1 || len(fields[0].Settings.MediaTypes) != 1 || !fields[0].Inline || fields[0].Field != clip.target.Field {
		t.Fatalf("inline settings %+v", fields)
	}
	fields[0].Settings.MediaTypes[0] = "application/invalid"
	for _, target := range []resource.UploadTarget{
		{Resource: "products", RecordID: "1", Field: "missing"},
		{Resource: "products", Field: "name"},
		{Resource: "products", RecordID: "2", Field: "name"},
	} {
		if _, err := ext.Media(p).AuthorizeUpload(ctx, target); !errors.Is(err, resource.ErrNotFound) {
			t.Errorf("invalid target %+v: %v", target, err)
		}
	}
	settings, err := ext.Media(p).AuthorizeUpload(ctx, clip.target)
	if err != nil || len(settings.MediaTypes) != 1 || settings.MediaTypes[0] != "video/mp4" {
		t.Fatalf("admission %+v: %v", settings, err)
	}
	next := snap
	next.Generation++
	source.current.Store(&next)
	if _, err = ext.Media(p).CompleteRichTextUpload(ctx, clip.target, "ready"); !errors.Is(err, access.ErrUnavailable) {
		t.Fatalf("changed generation: %v", err)
	}
	assertUnchangedClipParent(t, ctx, clip)
}

func TestRichTextCompletionRejectsRemovedAdmin(t *testing.T) {
	t.Parallel()
	clip, mod := clipResources(new(bool))
	p := flint.New(flint.Config{}, adminauth.Module(), access.Module(), mod)
	client := laraveltest.New(t, appearanceAppOptions(t, p, bootstrapGuardPrefix))
	client.Command("migrate --force").AssertSuccessful()
	owner := bootstrapAdmin(t, client, "owner@example.test")
	ctx := flint.WithPrincipal(client.Context(), owner)
	seedClips(t, ctx)
	if err := p.Access().Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
	waitForAccess(t, p)
	if _, err := ext.Media(p).AuthorizeUpload(ctx, clip.target); err != nil {
		t.Fatalf("initial admission: %v", err)
	}
	if _, err := db.Table(bootstrapGuardPrefix+"admin_accounts").WhereEq("email", "owner@example.test").
		Update(ctx, db.Values{"deleted_at": time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if _, err := ext.Media(p).CompleteRichTextUpload(ctx, clip.target, "ready"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("deleted actor: %v", err)
	}
	assertUnchangedClipParent(t, ctx, clip)
}

func TestRichTextCompletionRequiresCurrentEmailPolicy(t *testing.T) {
	t.Parallel()
	clip, mod := clipResources(new(bool))
	p := flint.New(flint.Config{}, adminauth.Module(), access.Module(), mod)
	opts := appearanceAppOptions(t, p, bootstrapGuardPrefix)
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	client := laraveltest.New(t, opts)
	client.Command("migrate --force").AssertSuccessful()
	owner := bootstrapAdmin(t, client, recoveryEmail)
	ctx := flint.WithPrincipal(client.Context(), owner)
	seedClips(t, ctx)
	startInvitationTestAccess(t, ctx, p)
	if _, err := ext.Media(p).AuthorizeUpload(ctx, clip.target); err != nil {
		t.Fatalf("initial admission: %v", err)
	}

	// The finalizer restores the original actor after a restart with stricter admission.
	clip, mod = clipResources(new(bool))
	p = flint.New(flint.Config{}, adminauth.Module(adminauth.Config{
		Security: adminauth.SecurityConfig{
			EmailVerification: adminauth.EmailVerificationRequired,
			Mail:              make(accountRecoveryMailbox, 1),
		},
	}), access.Module(), mod)
	opts.Packages = []laravel.Package{p}
	ctx = flint.WithPrincipal(laraveltest.New(t, opts).Context(), owner)
	startInvitationTestAccess(t, ctx, p)
	if _, err := ext.Media(p).CompleteRichTextUpload(ctx, clip.target, "ready"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unverified actor: %v", err)
	}
	assertUnchangedClipParent(t, ctx, clip)
	if _, err := db.Table(bootstrapGuardPrefix+"admin_accounts").WhereEq("email", recoveryEmail).
		Update(ctx, db.Values{"verified_email": recoveryEmail}); err != nil {
		t.Fatal(err)
	}
	if id, err := ext.Media(p).CompleteRichTextUpload(ctx, clip.target, "ready"); err != nil || id != "clip-1" {
		t.Fatalf("verified actor: %q %v", id, err)
	}
}

func assertUnchangedClipParent(t *testing.T, ctx context.Context, clip *completedClip) {
	t.Helper()
	assertConnectionCount(t, ctx, "inline_clips", 0)
	parent, err := model.Query[historyProduct]().Find(ctx, 1)
	if err != nil || clip.commits != 0 || parent.Name != "" || parent.Revision != 1 {
		t.Fatalf("parent %+v, commits %d, error %v", parent, clip.commits, err)
	}
}

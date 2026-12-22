package mediaresizer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/assurrussa/gouploads/host"
	laraveloutbox "github.com/assurrussa/laravel-go-uploads/drivers/outbox"
	media "github.com/assurrussa/laravel-go-uploads/integrations/mediaresizer"
	"github.com/assurrussa/outbox/outbox"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/resource"
)

const managedFiles = "flint_media_files"

// Profile is an opt-in processing policy for one or more declared file fields.
// When KeepOriginal is false, Primary replaces the source after every variant is ready.
type Profile struct {
	Name, MediaType, Primary string
	Presets                  []media.Preset
	Automatic, KeepOriginal  bool
}

type fieldProcessor struct {
	owner  *Processor
	policy Profile
}

// Field selects the declared profile for an upload field.
func (p *Processor) Field(name string) resource.FileProcessor {
	profile, ok := p.field(name)
	if !ok {
		return nil
	}
	return profile
}

func (p *Processor) field(name string) (fieldProcessor, bool) {
	for _, profile := range p.config.Profiles {
		if profile.Name == name {
			return fieldProcessor{owner: p, policy: profile}, true
		}
	}
	return fieldProcessor{}, false
}

// AttachmentField shares the image and video policies on a mixed attachment field.
func (p *Processor) AttachmentField(image, video string) resource.FileProcessor {
	images, hasImages := p.field(image)
	videos, hasVideos := p.field(video)
	if !hasImages || !hasVideos {
		return nil
	}
	return attachmentProcessor{images: images, videos: videos}
}

type attachmentProcessor struct{ images, videos fieldProcessor }

func (p attachmentProcessor) Automatic() bool { return p.videos.Automatic() }

func (p attachmentProcessor) Admit(ctx context.Context, file resource.CommittedFile) error {
	if strings.HasPrefix(resource.RichTextMediaMIME(file.Key), "video/") {
		return p.videos.Admit(ctx, file)
	}
	return p.images.Admit(ctx, file)
}

func (p attachmentProcessor) Lookup(
	ctx context.Context, target resource.UploadTarget, key, variant string,
) (resource.ProcessingResult, error) {
	return p.videos.Lookup(ctx, target, key, variant)
}

func (p attachmentProcessor) RetryFile(ctx context.Context, target resource.UploadTarget, key string) error {
	return p.videos.RetryFile(ctx, target, key)
}

func (p *Processor) mediaConfig(profile Profile) media.Config {
	// Retained definitions keep their original ID for in-flight work. New
	// definitions distinguish endpoints in both the version and continuation key.
	endpoint := sha256.Sum256([]byte(p.config.Endpoint))
	return media.Config{
		ProcessorIdentity: p.config.Endpoint, MediaType: profile.MediaType,
		ProfileID: fmt.Sprintf("%s/%d/%d/endpoint-%x", profile.Name, p.config.MaxBytes, p.config.QueueTimeout, endpoint),
		Primary:   profile.Primary, Presets: slices.Clone(profile.Presets),
		Window: p.config.QueueTimeout, MaxArtifactBytes: p.config.MaxBytes,
	}
}

func (p *Processor) validateManagedProfiles() error {
	seen := make(map[string]bool, len(p.config.Profiles))
	for _, policy := range p.config.Profiles {
		if policy.Name == "" || seen[policy.Name] || len(policy.Presets) == 0 {
			return errors.New("media profiles need unique names and at least one variant")
		}
		seen[policy.Name] = true
		if _, err := p.mediaConfig(policy).ProfileVersion(p.client); err != nil {
			return fmt.Errorf("media profile %q: %w", policy.Name, err)
		}
	}
	return nil
}

func (p fieldProcessor) Automatic() bool { return p.policy.Automatic }

type managedFile struct {
	ID           int64  `db:"id"`
	Actor        int64  `db:"actor"`
	Notify       bool   `db:"notify_actor"`
	Resource     string `db:"resource_key"`
	Record       string `db:"record_key"`
	Field        string `db:"field_key"`
	Profile      string `db:"profile_version"`
	Definition   string `db:"profile_definition"`
	Disk         string `db:"disk"`
	Original     string `db:"source_key"`
	Current      string `db:"current_key"`
	MIME         string `db:"mime"`
	KeepOriginal bool   `db:"keep_original"`
	Data         string `db:"file_data"`
	Renditions   string `db:"renditions"`
	Discarded    bool   `db:"discarded"`
	Created      int64  `db:"created_at"`
}

func (f managedFile) target() resource.UploadTarget {
	return resource.UploadTarget{Resource: f.Resource, RecordID: f.Record, Field: f.Field}
}

func managedMigration() db.Migration {
	return db.Migration{Name: "2026_12_11_150002_flint_media_files", Run: func(ctx context.Context) error {
		return schema.Create(ctx, managedFiles, func(t *schema.Blueprint) {
			t.ID()
			t.BigInteger("actor")
			t.Boolean("notify_actor")
			t.String("resource_key")
			t.String("record_key")
			t.String("field_key")
			t.String("profile_version")
			t.Text("profile_definition")
			t.String("disk")
			t.Text("source_key")
			t.Text("current_key")
			t.Char("source_identity").Length(64).Unique()
			t.Char("current_identity").Length(64).Index()
			t.String("mime")
			t.Boolean("keep_original")
			t.Text("file_data")
			t.Text("renditions")
			t.Boolean("discarded")
			t.BigInteger("created_at")
		})
	}}
}

func managedIdentity(target resource.UploadTarget, key string) string {
	value := strings.Join([]string{target.Resource, target.RecordID, target.Field, key}, "\x00")
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

type managedStorage struct{ writer *db.DB }

func (s managedStorage) query(ctx context.Context) *db.Query {
	return db.Table(managedFiles).On(s.writer.Within(ctx).Writer())
}

func (s managedStorage) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return db.Transaction(s.writer.Within(ctx).Context(ctx), fn)
}

func (s managedStorage) row(ctx context.Context, id int64) (managedFile, error) {
	return s.query(ctx).WhereEq("id", id).First[managedFile](ctx)
}

func (s managedStorage) lockRow(ctx context.Context, id int64) (managedFile, error) {
	return s.query(ctx).WhereEq("id", id).LockForUpdate().First[managedFile](ctx)
}

func managedOriginal(file managedFile, err error) (host.File, error) {
	if db.IsNotFound(err) {
		return host.File{}, nil
	}
	if err != nil {
		return host.File{}, err
	}
	data := new(host.FileData)
	if err := json.Unmarshal([]byte(file.Data), data); err != nil {
		return host.File{}, err
	}
	kind, err := host.GetFileTypeFromMimeType(file.MIME)
	if err != nil {
		return host.File{}, err
	}
	return host.File{
		ID: file.ID, UserID: &file.Actor, MimeType: file.MIME, FileType: kind,
		Data: data, CreatedAt: time.Unix(file.Created, 0),
	}, nil
}

func (s managedStorage) GetByID(ctx context.Context, id int64) (host.File, error) {
	return managedOriginal(s.row(ctx, id))
}

func (s managedStorage) GetByIDForUpdate(ctx context.Context, id int64) (host.File, error) {
	return managedOriginal(s.lockRow(ctx, id))
}

func (s managedStorage) Update(ctx context.Context, id int64, file host.File) error {
	data, err := json.Marshal(file.GetData())
	if err != nil {
		return err
	}
	_, err = s.query(ctx).WhereEq("id", id).Update(ctx, db.Values{"file_data": string(data)})
	return err
}

type managedRuntime struct {
	storage     managedStorage
	stage       *laraveloutbox.Producer
	actor       func(context.Context) (int64, error)
	byName      map[string]*media.Pipeline
	byVersion   map[string]*media.Pipeline
	definitions map[string]string
	panel       *flint.Panel
}

func (p *Processor) managedJobs(ctx context.Context, rt gouploads.ProcessingRuntime) (*managedRuntime, []*media.Pipeline, error) {
	if rt.Writer == nil || rt.Worker == nil || rt.ActorUUID == nil || rt.Panel == nil {
		return nil, nil, errors.New("media profiles require the Flint panel and GoUploads writer")
	}
	if p.config.Promote == nil {
		p.config.Promote = ext.Media(rt.Panel).PromoteFile
	}
	stage, err := laraveloutbox.NewProducer(rt.Writer, "gouploads_jobs")
	if err != nil {
		return nil, nil, err
	}
	m := &managedRuntime{
		storage: managedStorage{writer: rt.Writer}, stage: stage, actor: rt.Actor, panel: rt.Panel,
		byName: make(map[string]*media.Pipeline), byVersion: make(map[string]*media.Pipeline), definitions: make(map[string]string),
	}
	if err := rt.Worker.RegisterJobs(
		removeOriginal{storage: m.storage, panel: rt.Panel},
		removePartialRenditions{storage: m.storage},
	); err != nil {
		return nil, nil, err
	}
	profiles := make([]*media.Pipeline, 0, len(p.config.Profiles))
	for _, policy := range p.config.Profiles {
		definition := p.mediaConfig(policy)
		profile, err := p.buildManagedProfile(ctx, rt, m, definition)
		if err != nil {
			return nil, nil, err
		}
		snapshot, err := json.Marshal(definition)
		if err != nil {
			return nil, nil, err
		}
		profiles = append(profiles, profile)
		m.byName[policy.Name] = profile
		m.definitions[profile.ProfileVersion()] = string(snapshot)
	}
	previous, err := p.retainedProfiles(ctx, rt, m)
	if err != nil {
		return nil, nil, err
	}
	profiles = append(profiles, previous...)
	return m, profiles, nil
}

func (p *Processor) retainedProfiles(
	ctx context.Context, rt gouploads.ProcessingRuntime, m *managedRuntime,
) ([]*media.Pipeline, error) {
	snapshots, err := m.storage.query(ctx).WhereEq("renditions", "").Distinct().Pluck[string](ctx, "profile_definition")
	if err != nil {
		return nil, err
	}
	var retained []*media.Pipeline
	for _, snapshot := range snapshots {
		var definition media.Config
		if err := json.Unmarshal([]byte(snapshot), &definition); err != nil {
			return nil, err
		}
		version, err := definition.ProfileVersion(p.client)
		if err != nil {
			return nil, err
		}
		if _, registered := m.byVersion[version]; registered {
			continue
		}
		profile, err := p.buildManagedProfile(ctx, rt, m, definition)
		if err != nil {
			return nil, err
		}
		retained = append(retained, profile)
	}
	return retained, nil
}

func (p *Processor) buildManagedProfile(
	ctx context.Context, rt gouploads.ProcessingRuntime, m *managedRuntime, profile media.Config,
) (*media.Pipeline, error) {
	enabled := slices.ContainsFunc(p.config.Profiles, func(current Profile) bool {
		return current.MediaType == profile.MediaType
	})
	pipeline, err := media.New(profile, media.Dependencies{
		Client: p.client, Files: m.storage, Transaction: m.storage, ActorID: rt.ActorUUID, TransactionJobs: m.stage,
		ResolveDisk: func(ctx context.Context, file host.File) (*storage.Disk, error) {
			// Admission and reconciliation share job names across media types.
			// An absent field in a disabled module does not mean the source was detached.
			if !enabled {
				return nil, outbox.DeferAt(errors.New("media type is disabled"), time.Now().Add(time.Minute))
			}
			row, err := m.storage.row(ctx, file.ID)
			if err != nil || row.Original != file.GetData().Presets["main"].RelativePath || row.Renditions != "" {
				return nil, err
			}
			key, err := ext.Media(rt.Panel).ActiveKey(ctx, row.target())
			if errors.Is(err, resource.ErrNotFound) {
				return nil, nil //nolint:nilnil // The pipeline treats a nil disk as a detached source.
			}
			if err != nil || key != row.Original {
				return nil, err
			}
			return privateDisk(ctx, row.Disk)
		},
		BeforeReady: func(ctx context.Context, file host.File, result media.ReadyResult) error {
			return p.readyManaged(ctx, m, file, result)
		},
		BeforeDiscard: m.stageDiscard,
		OnReady: func(ctx context.Context, file host.File) {
			if p.config.OnReady == nil || file.UserID == nil {
				return
			}
			if row, err := m.storage.row(ctx, file.ID); err == nil && row.Notify {
				p.config.OnReady(ctx, rt.ActorUUID(*file.UserID))
			}
		},
	})
	if err != nil {
		return nil, err
	}
	// Remember paused versions for deduplication without exposing status or retry.
	if enabled {
		m.byVersion[pipeline.ProfileVersion()] = pipeline
	} else {
		m.byVersion[pipeline.ProfileVersion()] = nil
	}
	app := config.From(ctx).App
	base := p.config.PublicURL
	if base == "" {
		base = app.URL
	}
	return pipeline, pipeline.EnableNotifications(media.NotificationConfig{
		BaseURL: strings.TrimRight(base, "/") + routePrefix, SourceKey: app.Key, PreviousSourceKeys: app.PreviousKeys,
		ReconcileEvery: p.config.ReconcileEvery, IdleTimeout: p.config.IdleTimeout,
	}, rt.Writer, rt.Worker)
}

func (p fieldProcessor) Admit(ctx context.Context, file resource.CommittedFile) error {
	if !file.Process && (file.Resumable || !p.policy.Automatic) {
		return nil
	}
	mime := resource.RichTextMediaMIME(file.Key)
	if !strings.HasPrefix(mime, p.policy.MediaType+"/") {
		return nil
	}
	active := p.owner.active.Load()
	if active == nil || active.managed == nil {
		return errors.New("media processing worker unavailable")
	}
	return active.managed.admit(ctx, p.policy, file, mime)
}

func (m *managedRuntime) admit(ctx context.Context, policy Profile, file resource.CommittedFile, mime string) error {
	// Within falls back to the worker's pool for an unrelated transaction.
	// Check before even resolving the actor so admission cannot commit separately.
	if !db.InTransaction(ctx) || m.storage.writer.Within(ctx) != db.From(ctx) {
		return laraveloutbox.ErrTransactionRequired
	}
	pipeline := m.byName[policy.Name]
	if pipeline == nil {
		return errors.New("unknown installed media profile")
	}
	diskName := file.Disk
	if diskName == "" {
		diskName = config.From(ctx).Filesystems.Default
	}
	disk, err := privateDisk(ctx, diskName)
	if err != nil {
		return err
	}
	info, err := disk.Stat(ctx, file.Key)
	if err != nil {
		return err
	}
	actor := int64(0)
	if m.actor != nil {
		actor, _ = m.actor(ctx)
	}
	notify := actor > 0
	if actor <= 0 {
		actor = 1
	}
	data, err := json.Marshal(host.FileData{Presets: map[host.PresetName]host.FilePreset{
		"main": {RelativePath: file.Key, Size: info.Size, MimeType: mime, MediaType: policy.MediaType},
	}})
	if err != nil {
		return err
	}
	identity := managedIdentity(file.Target, file.Key)
	q := m.storage.query(ctx)
	created, err := q.InsertOrIgnore(ctx, db.Values{
		"actor": actor, "notify_actor": notify,
		"resource_key": file.Target.Resource, "record_key": file.Target.RecordID, "field_key": file.Target.Field,
		"profile_version": pipeline.ProfileVersion(), "profile_definition": m.definitions[pipeline.ProfileVersion()],
		"disk": diskName, "source_key": file.Key, "current_key": file.Key,
		"source_identity": identity, "current_identity": identity, "mime": mime, "keep_original": policy.KeepOriginal,
		"file_data": string(data), "renditions": "", "discarded": false, "created_at": time.Now().UTC().Unix(),
	})
	if err != nil || created == 0 {
		return err
	}
	row, err := q.WhereEq("source_identity", identity).First[managedFile](ctx)
	if err != nil {
		return err
	}
	return pipeline.Enqueue(ctx, row.ID)
}

func privateDisk(ctx context.Context, name string) (*storage.Disk, error) {
	switch disk := config.From(ctx).Filesystems.Disks[name].(type) {
	case config.LocalDisk:
		if !disk.Public {
			return storage.From(ctx).Disk(name), nil
		}
	case config.S3Disk:
		return storage.From(ctx).Disk(name), nil
	case config.CloudDisk:
		if disk.URL == "" {
			return storage.From(ctx).Disk(name), nil
		}
	}
	return nil, errors.New("media processing requires a private Laravel disk")
}

func (p fieldProcessor) Lookup(
	ctx context.Context, target resource.UploadTarget, key, variant string,
) (resource.ProcessingResult, error) {
	var result resource.ProcessingResult
	m := managedStorage{writer: db.From(ctx).Writer()}
	row, err := m.query(ctx).WhereEq("current_identity", managedIdentity(target, key)).First[managedFile](ctx)
	if db.IsNotFound(err) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if row.Discarded {
		return result, nil
	}
	if row.Renditions != "" {
		return publishedRendition(row, variant)
	}
	active := p.owner.active.Load()
	if active == nil || active.managed == nil || active.managed.byVersion[row.Profile] == nil {
		return result, nil
	}
	file, err := managedOriginal(row, nil)
	if err != nil {
		return result, err
	}
	result.State, err = active.managed.byVersion[row.Profile].NotificationState(ctx, file, row.Original)
	if result.State == "" && err == nil {
		result.State = resource.ProcessingPending
	}
	return result, err
}

// SavedRenditions serves versions already committed to host storage even when the processor is offline.
func SavedRenditions(
	ctx context.Context, target resource.UploadTarget, key, variant string,
) (resource.ProcessingResult, error) {
	var result resource.ProcessingResult
	ctx = db.Writer(ctx)
	present, err := schema.HasTable(ctx, managedFiles)
	if err != nil || !present {
		return result, err
	}
	m := managedStorage{writer: db.From(ctx).Writer()}
	row, err := m.query(ctx).WhereEq("current_identity", managedIdentity(target, key)).First[managedFile](ctx)
	if db.IsNotFound(err) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	return publishedRendition(row, variant)
}

func publishedRendition(row managedFile, variant string) (resource.ProcessingResult, error) {
	var result resource.ProcessingResult
	if row.Discarded || row.Renditions == "" {
		return result, nil
	}
	var ready media.ReadyResult
	if err := json.Unmarshal([]byte(row.Renditions), &ready); err != nil {
		return result, err
	}
	if variant == "" {
		variant = ready.Primary
	}
	if artifact := ready.Variants[variant]; artifact.RelativePath != "" {
		return resource.ProcessingResult{State: resource.ProcessingReady, Key: artifact.RelativePath}, nil
	}
	return result, nil
}

func (p fieldProcessor) RetryFile(ctx context.Context, target resource.UploadTarget, key string) error {
	active := p.owner.active.Load()
	if active == nil || active.managed == nil {
		return resource.ErrNotFound
	}
	m := active.managed
	row, err := m.storage.query(ctx).WhereEq("current_identity", managedIdentity(target, key)).First[managedFile](ctx)
	if db.IsNotFound(err) {
		return resource.ErrNotFound
	}
	if err != nil {
		return err
	}
	pipeline := m.byVersion[row.Profile]
	if pipeline == nil || row.Original != key || row.Renditions != "" {
		return resource.ErrNotFound
	}
	file, err := managedOriginal(row, nil)
	if err != nil {
		return err
	}
	return pipeline.RetryNotification(ctx, file, key)
}

const (
	removeOriginalJob          = "flint.media.remove_original"
	removePartialRenditionsJob = "flint.media.remove_partial_renditions"
)

func (p *Processor) readyManaged(ctx context.Context, m *managedRuntime, file host.File, result media.ReadyResult) error {
	row, err := m.storage.row(ctx, file.ID)
	if err != nil || row.Original != result.SourceKey || row.Renditions != "" {
		return err
	}
	metadata, err := json.Marshal(result)
	if err != nil {
		return err
	}
	changes := db.Values{"renditions": string(metadata)}
	var discarded bool
	if row.KeepOriginal {
		current, err := ext.Media(m.panel).ActiveKey(ctx, row.target())
		if err != nil && !errors.Is(err, resource.ErrNotFound) {
			return err
		}
		discarded = current != row.Original
	} else {
		current := result.Variants[result.Primary].RelativePath
		promoted, err := p.config.Promote(ctx, row.target(), row.Original, current)
		if err != nil {
			return err
		}
		if promoted {
			changes["current_key"], changes["current_identity"] = current, managedIdentity(row.target(), current)
		}
		discarded = !promoted
	}
	changes["discarded"] = discarded
	if discarded || !row.KeepOriginal {
		if _, err := m.stage.Put(ctx, removeOriginalJob, strconv.FormatInt(row.ID, 10), time.Now().UTC()); err != nil {
			return err
		}
	}
	_, err = m.storage.query(ctx).WhereEq("id", file.ID).Update(ctx, changes)
	return err
}

type removeOriginal struct {
	outbox.DefaultJob
	storage managedStorage
	panel   *flint.Panel
}

func (removeOriginal) Name() string { return removeOriginalJob }

func (j removeOriginal) Handle(ctx context.Context, payload string) error {
	id, err := strconv.ParseInt(payload, 10, 64)
	if err != nil || id <= 0 {
		return outbox.Permanent(errors.New("invalid media cleanup payload"))
	}
	row, err := j.storage.row(ctx, id)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.Renditions == "" {
		return nil
	}
	if row.Discarded {
		return reclaimUnusedRenditions(ctx, row)
	}
	if row.KeepOriginal || row.Original == row.Current {
		return nil
	}
	current, err := ext.Media(j.panel).ManagedKey(ctx, row.target())
	if err != nil && !errors.Is(err, resource.ErrNotFound) {
		return err
	}
	if current == row.Original {
		return nil
	}
	disk, err := privateDisk(ctx, row.Disk)
	if err != nil {
		return err
	}
	err = disk.Delete(ctx, row.Original)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func reclaimUnusedRenditions(ctx context.Context, row managedFile) error {
	disk, err := privateDisk(ctx, row.Disk)
	if err != nil {
		return err
	}
	var stored media.ReadyResult
	if err := json.Unmarshal([]byte(row.Renditions), &stored); err != nil {
		return err
	}
	for _, variant := range stored.Variants {
		if variant.RelativePath != row.Original {
			err := disk.Delete(ctx, variant.RelativePath)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

type partialRenditions struct {
	FileID int64    `json:"fileId"`
	Keys   []string `json:"keys"`
}

func (m *managedRuntime) stageDiscard(ctx context.Context, file host.File, keys []string) error {
	payload, err := json.Marshal(partialRenditions{FileID: file.ID, Keys: keys})
	if err != nil {
		return err
	}
	_, err = m.stage.Put(ctx, removePartialRenditionsJob, string(payload), time.Now().UTC())
	return err
}

type removePartialRenditions struct {
	outbox.DefaultJob
	storage managedStorage
}

func (removePartialRenditions) Name() string { return removePartialRenditionsJob }

func (j removePartialRenditions) Handle(ctx context.Context, payload string) error {
	var partial partialRenditions
	if err := json.Unmarshal([]byte(payload), &partial); err != nil || partial.FileID <= 0 || len(partial.Keys) == 0 {
		return outbox.Permanent(errors.New("invalid partial media cleanup payload"))
	}
	return j.storage.RunInTx(ctx, func(ctx context.Context) error {
		row, err := j.storage.lockRow(ctx, partial.FileID)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		// A restored record may already be processing again. The retry reserves
		// its paths under this same lock before writing to the private disk.
		return deleteUnreservedRenditions(ctx, row, partial.Keys)
	})
}

func deleteUnreservedRenditions(ctx context.Context, row managedFile, keys []string) error {
	var data host.FileData
	if err := json.Unmarshal([]byte(row.Data), &data); err != nil {
		return err
	}
	reserved := make(map[string]bool, len(data.Presets)+2)
	reserved[row.Original], reserved[row.Current] = true, true
	for _, preset := range data.Presets {
		reserved[preset.RelativePath] = true
	}
	disk, err := privateDisk(ctx, row.Disk)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if reserved[key] || !fs.ValidPath(key) || key == "." || strings.Contains(key, "\\") || path.Dir(key) != path.Dir(row.Original) {
			continue
		}
		if err := disk.Delete(ctx, key); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

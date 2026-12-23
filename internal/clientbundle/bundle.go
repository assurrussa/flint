// Package clientbundle validates embedded and host-provided Flint clients.
package clientbundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const Contract = 9

type Manifest struct {
	LazyDetail          bool            `json:"lazyDetail,omitempty"`
	IndependentSections bool            `json:"independentSections,omitempty"`
	RelationForms       bool            `json:"relationForms,omitempty"`
	HTMLEditor          bool            `json:"htmlEditor,omitempty"`
	TreePicker          bool            `json:"treePicker,omitempty"`
	GalleryEditor       bool            `json:"galleryEditor,omitempty"`
	SlugEditor          bool            `json:"slugEditor,omitempty"`
	ActionEffects       bool            `json:"actionEffects,omitempty"`
	TableSummaries      bool            `json:"tableSummaries,omitempty"`
	SoftDeleteModes     bool            `json:"softDeleteModes,omitempty"`
	MorphToSelect       bool            `json:"morphToSelect,omitempty"`
	FullPageView        bool            `json:"fullPageView,omitempty"`
	RichTextLinks       bool            `json:"richTextLinks,omitempty"`
	Client              panelweb.Client `json:"client"`
	Contract            int             `json:"contract"`
	Components          []string        `json:"components"`
	Pages               []string        `json:"pages"`
	Slots               []string        `json:"slots"`
	// Older contract-9 builds predate the per-file inventory.
	AssetHashes map[string]string `json:"assetHashes,omitempty"`
	// Optional build metadata for diagnostics. Never used for authorization.
	SDKVersion     string                       `json:"sdkVersion,omitempty"`
	SDKFingerprint string                       `json:"sdkFingerprint,omitempty"`
	Extensions     []string                     `json:"extensions,omitempty"`
	Owners         map[string]map[string]string `json:"owners,omitempty"`
}

type Bundle struct {
	Manifest
	Files   fs.FS
	Version string
	DevHMR  bool
}

// Dev constructs a local-only bundle for APP_ENV=local when Vite HMR is actively
// serving from a live dev server hot file. Production never calls Dev.
func Dev(client panelweb.Client) Bundle {
	return Bundle{
		Manifest: Manifest{
			Client:              client,
			Contract:            Contract,
			LazyDetail:          true,
			IndependentSections: true,
			RelationForms:       true,
			HTMLEditor:          true,
			TreePicker:          true,
			GalleryEditor:       true,
			SlugEditor:          true,
			ActionEffects:       true,
			TableSummaries:      true,
			SoftDeleteModes:     true,
			MorphToSelect:       true,
			FullPageView:        true,
			RichTextLinks:       true,
		},
		Version: "flint:dev:" + string(client),
		DevHMR:  true,
	}
}

func Supported(client panelweb.Client) bool {
	return client == panelweb.React || client == panelweb.Vue
}

func Load(client panelweb.Client, files fs.FS) (Bundle, error) {
	if !Supported(client) {
		return Bundle{}, fmt.Errorf("flint: unknown client %q", client)
	}

	if files == nil {
		return Bundle{}, fmt.Errorf(
			"flint: missing client assets for %q; set Config.ClientFS to github.com/assurrussa/flint-assets/%s.FS() or os.DirFS(...)",
			client, client,
		)
	}

	manifest, err := InspectManifest(files, client)
	if err != nil {
		return Bundle{}, err
	}

	fingerprint, err := fingerprintAssets(files, manifest.AssetHashes)
	if err != nil {
		return Bundle{}, fmt.Errorf("flint: fingerprint client assets: %w", err)
	}

	return Bundle{Manifest: manifest, Files: files, Version: "flint:" + string(client) + ":" + fingerprint}, nil
}

func InspectManifest(files fs.FS, client panelweb.Client) (Manifest, error) {
	data, err := fs.ReadFile(files, "flint-manifest.json")
	if err != nil {
		return Manifest{}, fmt.Errorf("flint: read %s client manifest: %w", client, err)
	}

	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("flint: decode client manifest: %w", err)
	}

	if manifest.Client != client || manifest.Contract != Contract {
		return Manifest{}, fmt.Errorf(
			"flint: expected %s client contract %d, got %q contract %d. Rebuild the client with the bundled SDK",
			client, Contract, manifest.Client, manifest.Contract)
	}

	if err := validateManifestIDs(manifest); err != nil {
		return Manifest{}, err
	}

	for _, name := range []string{"app.js", "style.css"} {
		if manifest.AssetHashes != nil && manifest.AssetHashes[name] == "" {
			return Manifest{}, fmt.Errorf("flint: missing %s hash in the client manifest", name)
		}
		info, err := fs.Stat(files, name)
		if err != nil {
			return Manifest{}, fmt.Errorf("flint: missing client asset %s: %w", name, err)
		}

		if !info.Mode().IsRegular() || info.Size() == 0 {
			return Manifest{}, fmt.Errorf("flint: empty or invalid client asset %s", name)
		}
	}

	return manifest, nil
}

func validateManifestIDs(manifest Manifest) error {
	for _, category := range []struct {
		name string
		ids  []string
	}{
		{name: "field component", ids: manifest.Components},
		{name: "page", ids: manifest.Pages},
		{name: "slot component", ids: manifest.Slots},
	} {
		seen := make(map[string]bool, len(category.ids))
		for _, id := range category.ids {
			if id == "" || seen[id] {
				return fmt.Errorf("flint: invalid or duplicate %s %q in the client manifest", category.name, id)
			}
			seen[id] = true
		}
	}

	return nil
}

// Requirements associates each required component with its declaring module.
type Requirements struct {
	Pages, Slots, Settings, Widgets map[string]string
}

func (b Bundle) Check(req Requirements) error {
	if b.DevHMR {
		return nil
	}
	for _, page := range slices.Sorted(maps.Keys(req.Pages)) {
		if !slices.Contains(b.Pages, page) {
			return missingRegistration(req.Pages[page], "page", page, "pagesDir or pages")
		}
	}
	for _, id := range slices.Sorted(maps.Keys(req.Slots)) {
		if !slices.Contains(b.Slots, id) {
			return missingRegistration(req.Slots[id], "slot component", id, "slots")
		}
	}
	for _, id := range slices.Sorted(maps.Keys(req.Settings)) {
		if !slices.Contains(b.Slots, id) {
			return missingRegistration(req.Settings[id], "settings component", id, "slots")
		}
	}
	for _, id := range slices.Sorted(maps.Keys(req.Widgets)) {
		if !slices.Contains(b.Slots, id) {
			return missingRegistration(req.Widgets[id], "custom widget component", id, "slots")
		}
	}

	return nil
}

func missingRegistration(owner, kind, id, registry string) error {
	return fmt.Errorf("%s requires %s %q in the selected client. Configure %s in flintBuild and rebuild the client",
		owner, kind, id, registry)
}

// Check the inventory during the existing version pass. Walk the actual
// filesystem, without opening any paths supplied by the manifest.
func fingerprintAssets(files fs.FS, expected map[string]string) (string, error) {
	pending := maps.Clone(expected)
	digest := sha256.New()
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		if !entry.Type().IsRegular() {
			return fmt.Errorf("client asset %q is not a regular file", path)
		}

		file, err := files.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		content := sha256.New()
		if _, err := io.Copy(content, file); err != nil {
			return err
		}

		hash := hex.EncodeToString(content.Sum(nil))
		if want, ok := pending[path]; ok {
			if hash != want {
				return fmt.Errorf("client asset %q differs from its manifest SHA-256. Rebuild and deploy the entire client", path)
			}
			delete(pending, path)
		}
		_, err = fmt.Fprintf(digest, "%s\x00%s", path, hash)

		return err
	})
	if err != nil {
		return "", err
	}
	if len(pending) > 0 {
		missing := slices.Sorted(maps.Keys(pending))
		return "", fmt.Errorf("missing client asset %q. Rebuild and deploy the entire client", missing[0])
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func (b Bundle) CheckComponents(definition resource.Descriptor) error {
	if b.DevHMR {
		return nil
	}
	if err := b.CheckCapabilities(definition); err != nil {
		return err
	}
	for _, field := range definition.Fields {
		for _, comp := range []string{field.Component, field.DisplayComponent, field.IndexComponent} {
			if comp != "" && !slices.Contains(b.Components, comp) {
				owner := fmt.Sprintf("flint: resource %s field %s", definition.Key, field.Key)
				return missingRegistration(owner, "component", comp, "fields")
			}
		}
	}
	return nil
}

// CheckCapabilities verifies built-in features independently of host registrations.
func (b Bundle) CheckCapabilities(definition resource.Descriptor) error {
	if !b.FullPageView && definition.Presentation != nil && definition.Presentation.View == resource.FullPage {
		return fmt.Errorf("flint: resource %s requires full-page record view (fullPageView). Rebuild the client with the bundled SDK",
			definition.Key)
	}
	if !b.LazyDetail && definition.Presentation != nil && definition.Presentation.LazyDetail {
		return fmt.Errorf("flint: resource %s requires lazy detail. Rebuild the client with the bundled SDK", definition.Key)
	}
	if !b.IndependentSections && laravelmodel.HasIndependentSections(definition.Presentation) {
		return fmt.Errorf("flint: resource %s requires independent sections. Rebuild the client with the bundled SDK", definition.Key)
	}
	many := slices.ContainsFunc(definition.Fields, func(f resource.Field) bool { return f.RelationMany })
	if !b.RelationForms && (definition.Snapshot || many) {
		return fmt.Errorf("flint: resource %s requires relation forms. Rebuild the client with the bundled SDK", definition.Key)
	}
	// Sections refer to these same compiled fields by key, including fields
	// that are only editable inside an independently saved section.
	for _, field := range definition.Fields {
		if field.Component != "" {
			continue
		}
		editable := field.Create || field.Update
		switch {
		case editable && field.Slug != nil && !b.SlugEditor:
			return fmt.Errorf("flint: resource %s field %s requires the Slug editor (slugEditor). "+
				"Refresh the SDK with `go run github.com/assurrussa/flint/cmd/flint-ui -client %s`, "+
				"update the lockfile and rebuild the client",
				definition.Key, field.Key, b.Client)
		case editable && field.Kind == resource.HTML && !b.HTMLEditor:
			return fmt.Errorf("flint: resource %s field %s requires the HTML editor. Rebuild the client with the bundled SDK",
				definition.Key, field.Key)
		case editable && field.Tree != nil && !b.TreePicker:
			return fmt.Errorf("flint: resource %s field %s requires the tree picker. Rebuild the client with the bundled SDK",
				definition.Key, field.Key)
		case field.Gallery != nil && !b.GalleryEditor:
			return fmt.Errorf("flint: resource %s field %s requires the gallery editor. Rebuild the client with the bundled SDK",
				definition.Key, field.Key)
		}
	}
	return nil
}

func MustSub(files fs.FS, path string) fs.FS {
	sub, err := fs.Sub(files, path)
	if err != nil {
		panic(err)
	}

	return sub
}

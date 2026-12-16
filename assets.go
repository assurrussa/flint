package flint

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

//go:embed views/app.html
var embeddedViews embed.FS

var panelViews = mustSub(embeddedViews, "views")

//go:embed ui/dist ui/scaffold/*/*.json ui/scaffold/*/*.ts ui/sdk/*.tgz
var browserFiles embed.FS

const clientContract = 9

type clientManifest struct {
	IndependentSections bool     `json:"independentSections,omitempty"`
	RelationForms       bool     `json:"relationForms,omitempty"`
	HTMLEditor          bool     `json:"htmlEditor,omitempty"`
	TreePicker          bool     `json:"treePicker,omitempty"`
	GalleryEditor       bool     `json:"galleryEditor,omitempty"`
	Client              Client   `json:"client"`
	Contract            int      `json:"contract"`
	Components          []string `json:"components"`
	Pages               []string `json:"pages"`
	Slots               []string `json:"slots"`
}

type clientBundle struct {
	independentSections bool
	relationForms       bool
	htmlEditor          bool
	treePicker          bool
	galleryEditor       bool
	files               fs.FS
	version             string
	components          []string
	pages               []string
	slots               []string
}

func supportedClient(client Client) bool {
	return client == React || client == Vue
}

func loadBundle(client Client, files fs.FS) (clientBundle, error) {
	if !supportedClient(client) {
		return clientBundle{}, fmt.Errorf("flint: unknown client %q", client)
	}

	if files == nil {
		files = mustSub(browserFiles, "ui/dist/"+string(client))
	}

	manifest, err := inspectManifest(files, client)
	if err != nil {
		return clientBundle{}, err
	}

	fingerprint, err := fingerprintAssets(files)
	if err != nil {
		return clientBundle{}, fmt.Errorf("flint: fingerprint client assets: %w", err)
	}

	return clientBundle{
		htmlEditor:          manifest.HTMLEditor,
		treePicker:          manifest.TreePicker,
		galleryEditor:       manifest.GalleryEditor,
		independentSections: manifest.IndependentSections,
		relationForms:       manifest.RelationForms,
		files:               files,
		version:             "flint:" + string(client) + ":" + fingerprint,
		components:          manifest.Components,
		pages:               manifest.Pages,
		slots:               manifest.Slots,
	}, nil
}

func inspectManifest(files fs.FS, client Client) (clientManifest, error) {
	data, err := fs.ReadFile(files, "flint-manifest.json")
	if err != nil {
		return clientManifest{}, fmt.Errorf("flint: read %s client manifest: %w", client, err)
	}

	var manifest clientManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return clientManifest{}, fmt.Errorf("flint: decode client manifest: %w", err)
	}

	if manifest.Client != client || manifest.Contract != clientContract {
		return clientManifest{}, fmt.Errorf(
			"flint: expected %s client contract %d, got %q contract %d. Rebuild the client with the bundled SDK",
			client, clientContract, manifest.Client, manifest.Contract)
	}

	if err := validateManifestIDs(manifest); err != nil {
		return clientManifest{}, err
	}

	for _, name := range []string{"app.js", "style.css"} {
		info, err := fs.Stat(files, name)
		if err != nil {
			return clientManifest{}, fmt.Errorf("flint: missing client asset %s: %w", name, err)
		}

		if !info.Mode().IsRegular() || info.Size() == 0 {
			return clientManifest{}, fmt.Errorf("flint: empty or invalid client asset %s", name)
		}
	}

	return manifest, nil
}

func validateManifestIDs(manifest clientManifest) error {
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

func (b clientBundle) checkRegistry(reg *registry) error {
	for _, page := range slices.Sorted(maps.Keys(reg.pages)) {
		if !slices.Contains(b.pages, page) {
			return fmt.Errorf("%s requires page %q in the selected client", reg.pages[page], page)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(reg.slotOwners)) {
		if !slices.Contains(b.slots, id) {
			return fmt.Errorf("%s requires slot component %q in the selected client", reg.slotOwners[id], id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(reg.settingSlots)) {
		if !slices.Contains(b.slots, id) {
			return fmt.Errorf("%s requires settings component %q in the selected client", reg.settingSlots[id], id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(reg.widgetComponents)) {
		if !slices.Contains(b.slots, id) {
			return fmt.Errorf("%s requires custom widget component %q in the selected client", reg.widgetComponents[id], id)
		}
	}

	return nil
}

func fingerprintAssets(files fs.FS) (string, error) {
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

		_, err = fmt.Fprintf(digest, "%s\x00%s", path, hex.EncodeToString(content.Sum(nil)))

		return err
	})

	return hex.EncodeToString(digest.Sum(nil)), err
}

func (b clientBundle) checkComponents(definition resource.Descriptor) error {
	if !b.independentSections && laravelmodel.HasIndependentSections(definition.Presentation) {
		return fmt.Errorf("flint: resource %s requires independent sections. Rebuild the client with the bundled SDK", definition.Key)
	}
	many := slices.ContainsFunc(definition.Fields, func(f resource.Field) bool { return f.RelationMany })
	if !b.relationForms && (definition.Snapshot || many) {
		return fmt.Errorf("flint: resource %s requires relation forms. Rebuild the client with the bundled SDK", definition.Key)
	}
	for _, field := range definition.Fields {
		if field.Kind == resource.HTML && (field.Create || field.Update) && field.Component == "" && !b.htmlEditor {
			return fmt.Errorf("flint: resource %s field %s requires the HTML editor. Rebuild the client with the bundled SDK",
				definition.Key, field.Key)
		}
		if field.Tree != nil && (field.Create || field.Update) && field.Component == "" && !b.treePicker {
			return fmt.Errorf("flint: resource %s field %s requires the tree picker. Rebuild the client with the bundled SDK",
				definition.Key, field.Key)
		}
		if field.Gallery != nil && field.Component == "" && !b.galleryEditor {
			return fmt.Errorf("flint: resource %s field %s requires the gallery editor. Rebuild the client with the bundled SDK",
				definition.Key, field.Key)
		}
		if field.Component != "" && !slices.Contains(b.components, field.Component) {
			return fmt.Errorf("flint: resource %s field %s requires component %q in the selected client",
				definition.Key, field.Key, field.Component)
		}
	}

	return nil
}

func mustSub(files fs.FS, path string) fs.FS {
	sub, err := fs.Sub(files, path)
	if err != nil {
		panic(err)
	}

	return sub
}

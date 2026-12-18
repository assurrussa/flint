package clientbundle_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/panelweb"
)

func TestBundleInventory(t *testing.T) {
	t.Parallel()
	for _, client := range []panelweb.Client{panelweb.React, panelweb.Vue} {
		t.Run(string(client), func(t *testing.T) {
			t.Parallel()
			files := fstest.MapFS{}
			hashes := map[string]string{}
			for _, name := range []string{"app.js", "style.css", "assets/IndexPage.js", "assets/shared.js", "assets/brand.svg"} {
				content := []byte("test asset " + name)
				hash := sha256.Sum256(content)
				hashes[name] = hex.EncodeToString(hash[:])
				files[name] = &fstest.MapFile{Data: content}
			}
			manifest := clientbundle.Manifest{Client: client, Contract: 9}
			load := func(inventory map[string]string, want string) {
				t.Helper()
				manifest.AssetHashes = inventory
				data, err := json.Marshal(manifest)
				if err != nil {
					t.Fatal(err)
				}
				files["flint-manifest.json"] = &fstest.MapFile{Data: data}
				bundle, err := clientbundle.Load(client, files, nil)
				if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
					t.Fatalf("expected %q, got %v", want, err)
				}
				if err == nil && (bundle.SlugEditor != manifest.SlugEditor || bundle.SDKVersion != manifest.SDKVersion ||
					bundle.SDKFingerprint != manifest.SDKFingerprint) {
					t.Fatalf("client metadata lost: %+v", bundle.Manifest)
				}
			}
			load(nil, "")    // A contract-9 client built before the inventory was added.
			load(hashes, "") // A verified client predating SDK identification.
			manifest.SlugEditor = true
			manifest.SDKVersion = "0.2.0"
			manifest.SDKFingerprint = strings.Repeat("a", 64)
			load(hashes, "")
			for path := range hashes {
				original := files[path]
				delete(files, path)
				load(hashes, path)
				files[path] = &fstest.MapFile{Data: []byte("different release")}
				load(hashes, path)
				files[path] = original
			}
			hashes["../outside.js"] = hashes["app.js"]
			load(hashes, "../outside.js")
			delete(hashes, "../outside.js")
			delete(hashes, "style.css")
			load(hashes, "style.css")
		})
	}
}

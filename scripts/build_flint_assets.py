#!/usr/bin/env python3
"""Stage the standalone github.com/assurrussa/flint-assets Go module from ui/dist."""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import sys

ROOT = Path(__file__).resolve().parent.parent

GO_MOD = """module github.com/assurrussa/flint-assets

go 1.24
"""

EMBED_GO = """// Package {client} embeds the prebuilt Flint {title} client bundle.
package {client}

import (
\t"embed"
\t"io/fs"
)

//go:embed all:dist
var embedded embed.FS

// FS returns the prebuilt Flint {title} client assets for flint.Config.ClientFS.
func FS() fs.FS {{
\tsub, err := fs.Sub(embedded, "dist")
\tif err != nil {{
\t\tpanic(err)
\t}}
\treturn sub
}}
"""

ASSETS_TEST_GO = """package assets_test

import (
\t"encoding/json"
\t"io/fs"
\t"testing"

\t"github.com/assurrussa/flint-assets/react"
\t"github.com/assurrussa/flint-assets/vue"
)

func TestEmbeddedClientsExposeValidManifests(t *testing.T) {
\tcases := []struct {
\t\tname string
\t\tfs   fs.FS
\t}{
\t\t{name: "react", fs: react.FS()},
\t\t{name: "vue", fs: vue.FS()},
\t}
\tfor _, tc := range cases {
\t\tt.Run(tc.name, func(t *testing.T) {
\t\t\tdata, err := fs.ReadFile(tc.fs, "flint-manifest.json")
\t\t\tif err != nil {
\t\t\t\tt.Fatalf("read flint-manifest.json: %v", err)
\t\t\t}
\t\t\tvar manifest struct {
\t\t\t\tClient   string `json:"client"`
\t\t\t\tContract int    `json:"contract"`
\t\t\t}
\t\t\tif err := json.Unmarshal(data, &manifest); err != nil {
\t\t\t\tt.Fatalf("decode manifest: %v", err)
\t\t\t}
\t\t\tif manifest.Client != tc.name {
\t\t\t\tt.Fatalf("manifest.client = %q, want %q", manifest.Client, tc.name)
\t\t\t}
\t\t\tif manifest.Contract <= 0 {
\t\t\t\tt.Fatalf("manifest.contract = %d, want > 0", manifest.Contract)
\t\t\t}
\t\t\tfor _, required := range []string{"app.js", "style.css"} {
\t\t\t\tinfo, err := fs.Stat(tc.fs, required)
\t\t\t\tif err != nil || info.Size() == 0 {
\t\t\t\t\tt.Fatalf("missing or empty %s: %v", required, err)
\t\t\t\t}
\t\t\t}
\t\t})
\t}
}
"""

README_MD = """# flint-assets

Prebuilt embedded React and Vue client bundles for [Flint](https://github.com/assurrussa/flint).

Zero external Go dependencies (standard library `embed` + `io/fs` only). Import only the client your application uses:

```go
import (
\t"github.com/assurrussa/flint"
\tflintreact "github.com/assurrussa/flint-assets/react"
)

panel := flint.New(flint.Config{
\tClient:   flint.React,
\tClientFS: flintreact.FS(),
}, flint.Shell()...)
```

Or for Vue:

```go
import (
\t"github.com/assurrussa/flint"
\tflintvue "github.com/assurrussa/flint-assets/vue"
)

panel := flint.New(flint.Config{
\tClient:   flint.Vue,
\tClientFS: flintvue.FS(),
}, flint.Shell()...)
```

Tagged in lockstep with `github.com/assurrussa/flint`.
"""


def assets_digest(directory: Path) -> str:
    """Bind every generated path, executable bit and file byte before Git staging."""
    entries = []
    for path in sorted(directory.rglob('*')):
        if path.is_symlink() or '.git' in path.relative_to(directory).parts:
            raise ValueError('Unexpected link or Git metadata in staged assets')
        if path.is_file():
            entries.append((path.relative_to(directory).as_posix(), bool(path.stat().st_mode & 0o111),
                            hashlib.sha256(path.read_bytes()).hexdigest()))
    return hashlib.sha256(json.dumps(entries, separators=(',', ':')).encode()).hexdigest()


def build_assets_module(dist_root: Path, out_dir: Path) -> None:
    if out_dir.exists():
        for child in out_dir.iterdir():
            if child.name == ".git":
                continue
            if child.is_dir():
                shutil.rmtree(child)
            else:
                child.unlink()
    else:
        out_dir.mkdir(parents=True, exist_ok=True)

    (out_dir / "go.mod").write_text(GO_MOD, encoding="utf-8")
    (out_dir / "README.md").write_text(README_MD, encoding="utf-8")
    (out_dir / "assets_test.go").write_text(ASSETS_TEST_GO, encoding="utf-8")
    license_src = ROOT / "LICENSE"
    if license_src.is_file():
        shutil.copy2(license_src, out_dir / "LICENSE")

    for client, title in (("react", "React"), ("vue", "Vue")):
        src = dist_root / client
        manifest = src / "flint-manifest.json"
        if not manifest.is_file():
            sys.exit(f"Missing {manifest}; run `make ui-build` first.")
        pkg_dir = out_dir / client
        pkg_dir.mkdir(parents=True, exist_ok=True)
        (pkg_dir / "embed.go").write_text(EMBED_GO.format(client=client, title=title), encoding="utf-8")
        if src.is_symlink() or any(path.is_symlink() for path in src.rglob('*')):
            raise ValueError('Unexpected symlink in client bundle')
        shutil.copytree(src, pkg_dir / "dist")


def main() -> None:
    parser = argparse.ArgumentParser(description="Build standalone flint-assets Go module")
    parser.add_argument("--dist", type=Path, default=ROOT / "ui" / "dist")
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    build_assets_module(args.dist.resolve(), args.out.resolve())
    print(f"Staged flint-assets module in {args.out}")


if __name__ == "__main__":
    main()

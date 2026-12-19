"""Verify a disposable host and its two independently versioned client archives."""
import base64
import hashlib
import io
import json
import os
import sys
import tarfile
from pathlib import Path


def vite_update(ui, source):
    """Return the selected scaffold's Vite pin only if the disposable host needs it."""
    scaffold = source / "ui/scaffold" / ui.name / "package.json"
    version = json.loads(scaffold.read_text())["devDependencies"]["vite"]
    current = json.loads((ui / "package.json").read_text())["devDependencies"]["vite"]
    return version if current != version else None


def archive(ui, source, stage):
    client = ui.name
    try:
        sdk = (ui / "flint-sdk.tgz").read_bytes()
        selected = (source / "ui/sdk" / f"flint-{client}.tgz").read_bytes()
    except OSError as exc:
        raise SystemExit(f"{client} {stage}: cannot read SDK archive: {exc}") from exc
    if sdk != selected:
        raise SystemExit(f"{client} {stage}: SDK archive differs from selected Go release")
    return sdk


def check_integrity(ui, sdk, stage):
    check_package(ui, sdk, stage, "@assurrussa/flint-" + ui.name, "SDK")


def check_package(ui, contents, stage, name, label=None):
    client = ui.name
    label = label or name
    try:
        lock = json.loads((ui / "package-lock.json").read_text())
        entry = lock["packages"]["node_modules/" + name]
        integrity = entry["integrity"]
    except (OSError, ValueError, KeyError, TypeError) as exc:
        raise SystemExit(f"{client} {stage}: cannot read {label} integrity: {exc}") from exc
    if integrity != "sha512-" + base64.b64encode(hashlib.sha512(contents).digest()).decode():
        raise SystemExit(f"{client} {stage}: invalid {label} lockfile integrity")

    # Read the selected release itself, including when upgrading an older client.
    try:
        with tarfile.open(fileobj=io.BytesIO(contents), mode="r:gz") as package:
            member = package.getmember("package/package.json")
            if not member.isfile():
                raise ValueError("package.json must be a regular file")
            manifest = json.load(package.extractfile(member))
        if not isinstance(manifest, dict) or manifest.get("name") != name:
            raise ValueError(f"expected package {name}")
    except (OSError, EOFError, ValueError, KeyError, tarfile.TarError) as exc:
        raise SystemExit(f"{client} {stage}: cannot read {label} package.json: {exc}") from exc
    if not manifest.get("version") or entry.get("version") != manifest["version"]:
        raise SystemExit(f"{client} {stage}: invalid {label} lockfile version")
    for key in ("dependencies", "peerDependencies", "peerDependenciesMeta"):
        # npm may omit empty dependency maps.
        expected = manifest.get(key, {})
        if not isinstance(expected, dict) or entry.get(key, {}) != expected:
            raise SystemExit(f"{client} {stage}: invalid {label} lockfile {key}")


def snapshot(ui):
    dist = ui / "dist"
    if not (dist / "flint-manifest.json").is_file():
        raise SystemExit(f"{ui.name} upgrade: missing original client manifest")
    paths = [ui / "package-lock.json", *dist.rglob("*")]
    return {p.relative_to(ui): hashlib.sha256(p.read_bytes()).digest() for p in paths if p.is_file()}


def sources(host):
    # Only the Go module files and the two client package locks/archives can change.
    allowed = {host / "go.mod", host / "go.sum"}
    for client in ("react", "vue"):
        ui = host / "flint-ui" / client
        allowed.update((ui / "flint-sdk.tgz", ui / "package-lock.json"))
    result = {}
    for directory, folders, names in os.walk(host):
        folders[:] = [name for name in folders if name not in ("node_modules", "dist")]
        for name in names:
            path = Path(directory) / name
            if path not in allowed:
                result[path.relative_to(host)] = hashlib.sha256(path.read_bytes()).digest()
    return result


def check_unchanged(before, after, stage):
    changed = sorted(key for key in before.keys() | after.keys() if before.get(key) != after.get(key))
    if changed:
        raise SystemExit(f"{stage}: unexpected change to {changed[0]}")


if __name__ == "__main__":
    directory, source, stage, *extensions = sys.argv[1:]
    ui = Path(directory)
    check_integrity(ui, archive(ui, Path(source), stage), stage)
    for extension in extensions:
        name, path = extension.split("=", 1)
        check_package(ui, Path(path).read_bytes(), stage, name)

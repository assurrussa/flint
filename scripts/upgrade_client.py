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
    """Use the same Vite pin as a fresh installation of this release."""
    scaffold = source / "ui/scaffold" / ui.name / "package.json"
    pins = scaffold if scaffold.with_name("package-lock.json").is_file() else source / "ui/package.json"
    version = json.loads(pins.read_text())["devDependencies"]["vite"]
    current = json.loads((ui / "package.json").read_text())["devDependencies"]["vite"]
    return version if current != version else None


def archive(ui, source, stage):
    client = ui.name
    try:
        selected = (source / "ui/sdk" / f"flint-{client}.tgz").read_bytes()
        copied = ui / "flint-sdk.tgz"
        if copied.is_file():
            sdk = copied.read_bytes()
            if sdk != selected:
                raise SystemExit(f"{client} {stage}: SDK archive differs from selected Go release")
            return sdk
    except OSError as exc:
        raise SystemExit(f"{client} {stage}: cannot read SDK archive: {exc}") from exc
    return selected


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


def package_files(contents):
    files = {}
    with tarfile.open(fileobj=io.BytesIO(contents), mode="r:gz") as archive:
        for member in archive:
            if member.isdir():
                continue
            key = member.name.removeprefix("package/")
            if not member.isfile() or key == member.name or key in files or ".." in Path(key).parts:
                raise ValueError("Unexpected archive entry")
            files[key] = hashlib.sha256(archive.extractfile(member).read()).hexdigest()
    return files


def package_proof(contents, version, integrity, files):
    return dict(version=version, sha256=hashlib.sha256(contents).hexdigest(), integrity=integrity,
                installedFiles=len(files),
                installedSHA256=hashlib.sha256(json.dumps(files, sort_keys=True).encode()).hexdigest())


def archive_proof(contents, name):
    """Derive the expected installation from a trusted Git object independently of npm."""
    with tarfile.open(fileobj=io.BytesIO(contents), mode="r:gz") as archive:
        meta = json.load(archive.extractfile("package/package.json"))
    if meta["name"] != name:
        raise ValueError("Unexpected archive identity")
    integrity = "sha512-" + base64.b64encode(hashlib.sha512(contents).digest()).decode()
    return package_proof(contents, meta["version"], integrity, package_files(contents))


def installed_package(ui, name, contents, stage):
    """Check the installed files even when two different archives have the same version."""
    check_package(ui, contents, stage, name)
    path = ui / "node_modules" / name
    lock = json.loads((ui / "package-lock.json").read_text())["packages"]["node_modules/" + name]
    if lock.get("resolved") != "file:flint-sdk.tgz" or path.resolve() != ui.resolve() / "node_modules" / name:
        raise SystemExit(f"{name} {stage}: expected a local SDK archive")
    if any(item.is_symlink() for item in path.rglob("*")):
        raise SystemExit(f"{name} {stage}: expected a clean npm installation")
    actual = {item.relative_to(path).as_posix(): hashlib.sha256(item.read_bytes()).hexdigest()
              for item in path.rglob("*") if item.is_file() and "node_modules" not in item.relative_to(path).parts}
    check_unchanged(package_files(contents), actual, f"{name} {stage}")
    metadata = json.loads((path / "package.json").read_text())
    return package_proof(contents, metadata["version"], lock["integrity"], actual)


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

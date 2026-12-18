"""Verify a disposable host and its two independently versioned client archives."""
import base64
import hashlib
import json
import os
import sys
from pathlib import Path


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
    client = ui.name
    try:
        lock = json.loads((ui / "package-lock.json").read_text())
        integrity = lock["packages"]["node_modules/@assurrussa/flint-" + client]["integrity"]
    except (OSError, ValueError, KeyError, TypeError) as exc:
        raise SystemExit(f"{client} {stage}: cannot read SDK integrity: {exc}") from exc
    if integrity != "sha512-" + base64.b64encode(hashlib.sha512(sdk).digest()).decode():
        raise SystemExit(f"{client} {stage}: invalid SDK lockfile integrity")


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
    # The separate Catalog consumer also verifies its installed SDK before npm.
    directory, source, stage = sys.argv[1:]
    ui = Path(directory)
    check_integrity(ui, archive(ui, Path(source), stage), stage)

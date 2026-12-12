"""Supply an unpublished sibling audit module to the isolated consumer proxy."""

import json
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path

workspace, proxy = map(Path, sys.argv[1:])
module = "github.com/assurrussa/laravel-go-audit"
config = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"], cwd=workspace))
local = next((r["New"] for r in config.get("Replace") or [] if r["Old"]["Path"] == module), None)
if not local or local.get("Version"):
    sys.exit(0)

root = workspace / local["Path"]
version = next(row["Version"] for row in config["Require"] if row["Path"] == module)
output = proxy / module / "@v"
output.mkdir(parents=True)
(output / (version + ".info")).write_text(
    json.dumps({"Version": version, "Time": "2026-12-12T20:00:00Z"}), encoding="utf-8"
)
shutil.copyfile(root / "go.mod", output / (version + ".mod"))
names = subprocess.check_output(
    ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"], cwd=root,
).decode().split("\0")
with zipfile.ZipFile(output / (version + ".zip"), "w", zipfile.ZIP_DEFLATED) as archive:
    for name in sorted(names):
        path = root / name
        if name and path.is_file() and not path.is_symlink():
            archive.write(path, f"{module}@{version}/{name}")

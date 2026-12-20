"""Exercise one identical HTTP → queue import in both clients and four modes."""
import os
import re
import subprocess
import tempfile
import time
from pathlib import Path


if not __debug__:
    raise SystemExit("Telemetry verification requires Python assertions")


def check_file(path, role, extended):
    assert path.is_file() and path.stat().st_mode & 0o077 == 0, path
    samples = path.read_text()
    assert not any(value in samples.lower() for value in (
        "select ", "insert ", "demo-products", "/panel", "filter.", "queued lamp",
        "queue-001", "backgroundjob", "laravel", "northwind", "catalog.csv",
    )), path
    for line in samples.splitlines():
        assert re.fullmatch(
            rf'flint_[a-z_]+\{{process="{role}"(?:,(?:status|outcome|phase)="[a-z0-9 ]+")?\}} [0-9.e+-]+',
            line,
        ), line

    def sample(key, extra=""):
        prefix = f'flint_{key}{{process="{role}"{extra}}} '
        values = [float(s[len(prefix):]) for s in samples.splitlines() if s.startswith(prefix)]
        assert len(values) == 1, (path, prefix, samples)
        return values[0]

    assert sample("db_max_connections") > 0 and sample("db_waits_total") >= 0
    web = role == "web"
    assert (sample("http_requests_total", ',status="2xx"') > 0) == web, samples
    assert sample("queue_attempts_total", ',outcome="succeeded"') == (0 if web else 3), samples
    assert ("flint_import_" in samples) == extended
    if extended:
        assert sample("import_rows_total") == (0 if web else 1), samples
        if not web:
            assert sample("import_files_total", ',phase="read"') >= 2
            assert sample("import_batches_total", ',phase="validate"') >= 2
            assert sample("import_files_total", ',phase="write"') == 1
    print(f"{path.parent.name} {role}: private process counters passed", flush=True)


def exercise(root, binary, mode, export):
    output = root / (mode if export else "disabled-export")
    for client in ("react", "vue"):
        (output / client).mkdir(mode=0o700, parents=True)
    env = dict(os.environ, FLINT_TEST_STARTER_BIN=binary, FLINT_TEST_CLIENTS="react,vue",
               FLINT_TEST_OPERATIONS="1", FLINT_TEST_TELEMETRY=mode,
               FLINT_TEST_METRICS_DIR=str(output) if export else "")
    started = time.monotonic()
    subprocess.run([env.get("NPM", "npm"), "--prefix", "examples/starter/web", "run",
                    "test:browser", "--", "--grep", "^.*queued import remaps a stored source"],
                   env=env, check=True)
    for client in ("react", "vue"):
        directory = output / client
        if mode == "off" or not export:
            assert not list(directory.iterdir()), directory
        else:
            for role in ("web", "worker"):
                check_file(directory / f"flint-{role}.prom", role, mode == "extended")
    print(f"Telemetry mode={mode} export={export} passed in {time.monotonic()-started:.1f}s", flush=True)


with tempfile.TemporaryDirectory(prefix="flint-telemetry-") as temp:
    root = Path(temp).resolve()
    binary = os.getenv("FLINT_TEST_STARTER_BIN")
    if not binary:
        binary = str(root / "starter")
        subprocess.run([os.getenv("GO", "go"), "-C", "examples/starter", "build", "-o", binary, "."], check=True)
    for mode, export in (("off", True), ("extended", False), ("basic", True), ("extended", True)):
        exercise(root, binary, mode, export)

"""Exercise one identical HTTP → queue import in both clients and four modes."""
from concurrent.futures import ThreadPoolExecutor
import os
import re
import socket
import subprocess
import sys
import tempfile
import time
from pathlib import Path


if not __debug__:
    raise SystemExit("Telemetry verification requires Python assertions")


def allocate_ports(count):
    socks = []
    try:
        out = []
        for _ in range(count):
            sock = socket.socket()
            sock.bind(("127.0.0.1", 0))
            socks.append(sock)
            out.append(str(sock.getsockname()[1]))
        return out
    finally:
        for sock in socks:
            sock.close()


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
    return f"{path.parent.name} {role}: private process counters passed"


def exercise(root, binary, mode, export, ports):
    label = mode if export else "disabled-export"
    output = root / label
    for client in ("react", "vue"):
        (output / client).mkdir(mode=0o700, parents=True)
    base_profile = os.environ.get("FLINT_CHECK_PROFILE", f"telemetry_{os.getpid()}")
    env = dict(os.environ, FLINT_TEST_STARTER_BIN=binary, FLINT_TEST_CLIENTS="react,vue",
               FLINT_TEST_OPERATIONS="1", FLINT_TEST_TELEMETRY=mode,
               FLINT_TEST_METRICS_DIR=str(output) if export else "",
               FLINT_REACT_PORT=ports[0], FLINT_VUE_PORT=ports[1],
               FLINT_CHECK_PROFILE=f"{base_profile}_{label.replace('-', '_')}")
    started = time.monotonic()
    proc = subprocess.run([env.get("NPM", "npm"), "--prefix", "examples/starter/web", "run",
                           "test:browser", "--", "--grep", "^.*queued import remaps a stored source"],
                          env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    logs = [proc.stdout]
    if proc.returncode != 0:
        return proc.returncode, "".join(logs)
    for client in ("react", "vue"):
        directory = output / client
        if mode == "off" or not export:
            assert not list(directory.iterdir()), directory
        else:
            for role in ("web", "worker"):
                logs.append(check_file(directory / f"flint-{role}.prom", role, mode == "extended") + "\n")
    logs.append(f"Telemetry mode={mode} export={export} passed in {time.monotonic()-started:.1f}s\n")
    return 0, "".join(logs)


with tempfile.TemporaryDirectory(prefix="flint-telemetry-") as temp:
    root = Path(temp).resolve()
    binary = os.getenv("FLINT_TEST_STARTER_BIN")
    if not binary:
        binary = str(root / "starter")
        subprocess.run([os.getenv("GO", "go"), "-C", "examples/starter", "build", "-o", binary, "."], check=True)
    cases = (("off", True), ("extended", False), ("basic", True), ("extended", True))
    ports = allocate_ports(len(cases) * 2)
    paired = [(mode, export, (ports[i * 2], ports[i * 2 + 1])) for i, (mode, export) in enumerate(cases)]
    if os.environ.get("FLINT_TEST_SERIAL") == "1":
        results = [exercise(root, binary, mode, export, p) for mode, export, p in paired]
    else:
        with ThreadPoolExecutor(max_workers=len(cases)) as pool:
            results = list(pool.map(lambda item: exercise(root, binary, *item), paired))
    failed = False
    for code, out in results:
        if out:
            sys.stdout.write(out)
        sys.stdout.flush()
        if code != 0:
            failed = True
    if failed:
        raise SystemExit(1)

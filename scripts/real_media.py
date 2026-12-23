"""Run the optional real processor acceptance on disposable, loopback-only infrastructure."""
import base64
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from http.client import HTTPConnection
import json
from pathlib import Path
import os
import re
import shlex
import secrets
import socket
import subprocess
import tarfile
import tempfile
import time

from check_all import concurrency
from fixture_env import fixture_environment, real_media_environment
from upgrade_database import databases


ROOT = Path(__file__).resolve().parents[1]
STARTER = ROOT / "examples/starter"
GO = os.environ.get("GO", "go")
VERSION = "v0.0.12"
REVISION = "1bf91178204ccd1430c487203da27b60bf998f4c"
BROWSER = "TestBrowserRealMediaProcessing"
RECOVERY = "TestRealMediaRecovery"
CLIENTS = ("react", "vue")
POLICIES = ("replace", "keep")
PHASES = ("inflight", "missed", "reconcile", "failure", "disabled", "retry")


def prepare_source(root):
    source = os.environ.get("FLINT_TEST_MEDIA_RESIZER_SOURCE")
    if not source or not Path(source).is_dir():
        raise SystemExit("Set FLINT_TEST_MEDIA_RESIZER_SOURCE to a local Media Resizer checkout")
    env = fixture_environment()
    # Archive the pinned object. Ignore working tree changes, ignored files,
    # local .env and any stale binaries in the caller's checkout.
    with tempfile.TemporaryFile() as stream:
        subprocess.run(["git", "--no-replace-objects", "archive", "--format=tar", REVISION],
                       cwd=source, env=env, stdout=stream, check=True, timeout=60)
        stream.seek(0)
        with tarfile.open(fileobj=stream) as archive:
            archive.extractall(root, filter="data")
    (root / ".env").touch(exist_ok=False)
    subprocess.run([GO, "build", "-mod=readonly", "-o", "./bin/", "./cmd/service", "./cmd/cli"],
                   cwd=root, env=env, timeout=360, check=True)


def private_database(new_db, name):
    # The disposable server's administrator account never reaches a processor.
    db = new_db("flint_media_" + name)
    role = db.name  # validated ASCII identifier from Server.database
    password = secrets.token_hex(24)
    db.sql(f"CREATE ROLE {role} LOGIN PASSWORD '{password}'; "
           f"ALTER DATABASE {role} OWNER TO {role}; REVOKE CONNECT ON DATABASE {role} FROM PUBLIC")
    return f"postgres://{role}:{password}@" + db.url.partition("@")[2]


class Worker:
    def __init__(self, root, database, data, address, signed=False):
        self.root = root
        self.address = address
        self.url = "http://" + self.address
        self.basic = "fixture:" + secrets.token_hex(24)
        self.secret = secrets.token_hex(32) if signed else ""
        self.proc = None
        self.log = data / "worker.log"
        template = (root / "configs/config.example.toml").read_text()
        template = re.sub(r'(?m)^(secret|endpoint) = .*$', r'\1 = ""', template)
        template = template.replace('addr = ":8080"', f'addr = "{self.address}"')
        (data / "local.toml").write_text(template)
        for name in ("files", "tmp", "work"):
            (data / name).mkdir()
        self.env = dict(fixture_environment(), CONFIG_PATH=str(data / "local.toml"),
                        DATABASE_DRIVER="pgsql", POSTGRESQL_CONNECTION_URL=database, TMPDIR=str(data / "tmp"),
                        BACKEND_API_LOCAL_ADDR=self.address, SERVER_BASIC_AUTH=self.basic,
                        SERVER_AUTH_MODE="basic", LOG_LEVEL="warn", SERVER_API_MAX_REQUEST="1000",
                        SERVER_API_JWT_SECRET_KEY=secrets.token_hex(32), SERVER_CSRF_JWT_SECRET_KEY=secrets.token_hex(32),
                        MEDIA_STORAGE_DIR=str(data / "files"), MEDIA_STORAGE_TMP_DIR=str(data / "tmp"),
                        MEDIA_PROCESSORS_WORK_DIR=str(data / "work"), MEDIA_VIDEO_THREADS="1", MEDIA_VIDEO_PRESET="ultrafast",
                        MEDIA_SIGN_FILE_SECRET=secrets.token_hex(32), MEDIA_SIGN_PUBLIC_BASE_URL=self.url,
                        MEDIA_WEBHOOK_RETRY_GAP="1s", MEDIA_WEBHOOK_SECRET=self.secret,
                        MEDIA_IMAGE_CONCURRENCY="1", MEDIA_OUTBOX_WORKERS="2", WEBHOOK_OUTBOX_WORKERS="1",
                        OUTBOX_IDLE_TIME="1s", NO_PROXY="*", no_proxy="*")

        image = os.environ.get("FLINT_TEST_VIPS_IMAGE")
        if image:
            if not re.fullmatch("sha256:[0-9a-f]{64}", image):
                raise ValueError("use the immutable local image ID for libvips")
            # Mount only synthetic input and output. The worker's own
            # configuration, API credential and queue stay on the host.
            binaries = data / "tools"
            binaries.mkdir()
            work = data / "work"
            for name in ("vips", "vipsthumbnail", "vipsheader"):
                command = ["docker", "run", "--rm", "--pull=never", "--network=none",
                           "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
                           "--tmpfs=/tmp:size=64m", "--user", f"{os.getuid()}:{os.getgid()}",
                           "-e", "VIPS_CONCURRENCY=1", "-v", f"{work}:{work}", "-w", str(work),
                           "--entrypoint", name, image]
                binary = binaries / name
                binary.write_text('#!/bin/sh\nexec ' + shlex.join(command) + ' "$@"\n')
                binary.chmod(0o700)
            self.env["PATH"] = str(binaries) + os.pathsep + self.env["PATH"]

    def migrate(self):
        with self.log.open("ab") as log:
            result = subprocess.run(["bin/cli", "migrator", "-c=up"], cwd=self.root, env=self.env,
                                    stdout=log, stderr=subprocess.STDOUT, timeout=90)
        if result.returncode:
            raise RuntimeError("migrator failed")

    def tools(self):
        versions = {}
        for tool, flag in (("ffmpeg", "-version"), ("vips", "--version"), ("vipsthumbnail", "--version")):
            result = subprocess.run([tool, flag], env=self.env, cwd=self.root,
                                    capture_output=True, text=True, timeout=45, check=True)
            match = re.search(r"\b\d+\.\d+(?:\.\d+)?\b", result.stdout)
            if not match:
                raise RuntimeError(f"could not identify {tool} version")
            versions[tool] = match[0]
        return versions

    def start(self):
        with self.log.open("ab") as log:
            self.proc = subprocess.Popen(["bin/service"], cwd=self.root, env=self.env, stdout=log, stderr=subprocess.STDOUT)
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline and self.proc.poll() is None:
            http = HTTPConnection(self.address, timeout=1)
            try:
                http.request("GET", "/healthz")
                if http.getresponse().status == 200:
                    return
            except OSError:
                pass
            finally:
                http.close()
            time.sleep(.15)
        raise RuntimeError("no healthy MediaResizer on loopback")

    def issue_token(self):
        http = HTTPConnection(self.address, timeout=6)
        try:
            http.request("POST", "/api/v1/tokens", json.dumps({"name": "flint-fixture"}), {
                "Content-Type": "application/json", "X-Ops-Request": "1",
                "Authorization": "Basic " + base64.b64encode(self.basic.encode()).decode(),
            })
            response = http.getresponse()
            if response.status not in (200, 201):
                raise RuntimeError("cannot create test token, HTTP " + str(response.status))
            token = json.load(response).get("token")
            if not token:
                raise RuntimeError("no token returned")
            return token
        finally:
            http.close()

    def stop(self, *, crash=False):
        if crash and (self.proc is None or self.proc.poll() is not None):
            raise RuntimeError("expected a running worker during source transfer")
        if self.proc is None:
            return
        if crash or self.proc.poll() is None:
            if crash:
                self.proc.kill()
            else:
                self.proc.terminate()
            try:
                self.proc.wait(timeout=18)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                self.proc.wait(timeout=10)
        self.proc = None


@contextmanager
def worker(root, database, signed=False):
    with tempfile.TemporaryDirectory(prefix="flint-real-media.") as data, socket.socket() as reservation:
        reservation.bind(("127.0.0.1", 0))
        server = Worker(root, database, Path(data), "127.0.0.1:" + str(reservation.getsockname()[1]), signed)
        try:
            server.versions = server.tools()
            server.migrate()
            reservation.close()
            server.start()
            server.token = server.issue_token()
            yield server
        finally:
            server.stop()


def supervised(env, root, server, cmd):
    with tempfile.TemporaryDirectory(prefix="media-control.") as directory, tempfile.TemporaryFile() as log:
        env["FLINT_TEST_MEDIA_RECOVERY_DIR"] = directory
        env["TMPDIR"] = directory
        with subprocess.Popen(cmd, env=env, cwd=root, stdout=log, stderr=subprocess.STDOUT) as process:
            deadline = time.monotonic() + 1500
            try:
                while process.poll() is None:
                    if time.monotonic() >= deadline:
                        raise RuntimeError("real media acceptance timed out")
                    for action in ("crash", "stop", "start", "short-reserve", "normal-reserve"):
                        marker = Path(directory) / action
                        if not marker.exists():
                            continue
                        if action != "start":
                            server.stop(crash=action == "crash")
                        if action == "short-reserve":
                            # Bound recovery after a crash and retries on damaged input.
                            server.env["OUTBOX_RESERVE_FOR"] = "4s"
                        elif action == "normal-reserve":
                            server.env.pop("OUTBOX_RESERVE_FOR", None)
                        if action in ("short-reserve", "normal-reserve"):
                            port = int((Path(directory) / "port").read_text())
                            if not 1024 <= port <= 65535:
                                raise ValueError("expected a private relay port")
                            server.env["MEDIA_SIGN_PUBLIC_BASE_URL"] = f"http://127.0.0.1:{port}"
                        if action not in ("stop", "crash"):
                            server.start()
                        print("MediaResizer", action, flush=True)
                        marker.unlink()
                    time.sleep(.2)
            finally:
                if process.poll() is None:
                    process.kill()
        log.seek(0)
        return subprocess.CompletedProcess(cmd, process.returncode, log.read().decode(errors="replace"))


def expected_cases(test):
    expected = [test] + [f"{test}/{client}" for client in CLIENTS]
    if test == RECOVERY:
        expected.extend(f"{test}/{client}/{policy}/{phase}"
                        for client in CLIENTS for policy in POLICIES for phase in PHASES)
    return expected


def require_pass(test, result, pair=None):
    # Do not echo the raw go test stream. It may contain signed URLs.
    statuses = re.findall(r"(?m)^\s*--- (PASS|FAIL|SKIP): ([\w/]+) ", result.stdout)
    expected = expected_cases(test)
    if pair:
        client, policy = pair
        prefix = f"{test}/{client}/{policy}"
        expected = [test, f"{test}/{client}", prefix, *(f"{prefix}/{phase}" for phase in PHASES)]
    passed = {name for status, name in statuses if status == "PASS"}
    missing = [name for name in expected if name not in passed]
    if result.returncode or missing or any(status != "PASS" for status, _ in statuses):
        raise RuntimeError("missing successful real media cases: " + ", ".join(missing or [test]))
    return expected[1:]


def run(binary, server, test, pair=None):
    managed = not server.secret
    protocol = "per-attempt proof" if managed else "legacy HMAC"
    print(test, protocol, *(pair or ()), flush=True)
    playwright = STARTER / "web/node_modules/playwright/index.mjs"
    env = real_media_environment(playwright, server.url, server.token, managed=managed, secret=server.secret)
    selector = "/".join("^" + part + "$" for part in (test, *(pair or ())))
    cmd = [str(binary), "-test.count=1", "-test.v", "-test.run=" + selector]
    if test == RECOVERY:
        result = supervised(env, STARTER, server, cmd + ["-test.failfast", "-test.timeout=25m"])
    else:
        result = subprocess.run(cmd + ["-test.timeout=10m"], env=env, cwd=STARTER, text=True, timeout=600,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    confirmed = require_pass(test, result, pair)
    for name in confirmed:
        print("PASS", name, flush=True)
    return {"test": test, "protocol": protocol, "passed": confirmed}


def combine_recovery(rows):
    # Each pair owns one worker and keeps all dependent phases in the same process.
    passed = {case for row in rows for case in row["passed"]}
    expected = expected_cases(RECOVERY)[1:]
    anchors = {f"{RECOVERY}/{client}/{policy}" for client in CLIENTS for policy in POLICIES}
    if (len(rows) != len(anchors) or passed != set(expected) | anchors or
            any(row["test"] != RECOVERY or row["protocol"] != "per-attempt proof" for row in rows)):
        raise RuntimeError("incomplete real media recovery matrix")
    return {"test": RECOVERY, "protocol": "per-attempt proof", "passed": expected}


def run_matrix(root):
    binary = root / "starter.test"
    subprocess.run([GO, "test", "-race", "-c", "-o", str(binary), "."],
                   cwd=STARTER, env=fixture_environment(), check=True, timeout=600)
    jobs = min(4, concurrency({"FLINT_CHECK_JOBS": "4", **os.environ}))
    pairs = [(client, policy) for client in CLIENTS for policy in POLICIES]
    with databases("postgres") as new_db:
        def invoke(name, pair=None, signed=False):
            database = private_database(new_db, name)
            with worker(root, database, signed) as server:
                return run(binary, server, RECOVERY if pair else BROWSER, pair), server.versions

        with ThreadPoolExecutor(max_workers=jobs) as pool:
            attempts = [pool.submit(invoke, "_".join(pair), pair) for pair in pairs]
            managed = pool.submit(invoke, "browser")
            legacy = pool.submit(invoke, "legacy", signed=True)
            rows = [future.result() for future in attempts]
            browser, tools = managed.result()
            signed, legacy_tools = legacy.result()
    if legacy_tools != tools or any(versions != tools for _, versions in rows):
        raise RuntimeError("inconsistent processor tool versions")
    return [browser, combine_recovery([row for row, _ in rows]), signed], tools


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def main():
    directory = os.environ.get("FLINT_REPORT_DIR")
    target = Path(directory).resolve() / "real-media.json" if directory else None
    if target and (target.is_relative_to(ROOT) or target.exists()):
        raise SystemExit("Use a fresh FLINT_REPORT_DIR outside the repository")
    commit = git("rev-parse", "HEAD")
    if target and git("status", "--porcelain"):
        raise SystemExit("Evidence requires a clean checkout")
    print("Media Resizer", VERSION, REVISION, "Flint", commit, flush=True)
    with tempfile.TemporaryDirectory(prefix="flint-media-source.") as work:
        root = Path(work)
        prepare_source(root)
        results, versions = run_matrix(root)
    if target:
        if git("rev-parse", "HEAD") != commit or git("status", "--porcelain"):
            raise SystemExit("Checkout changed during acceptance")
        report = {
            "flint": commit, "processor": {"version": VERSION, "commit": REVISION, "tools": versions},
            "browser": "Chromium", "recovery": "Starter HTTP and private disk",
            "faults": ["worker crash during source transfer", "rejected and dropped callback", "processor stop/start", "temporary status outage",
                       "truncated download to real worker", "repeat and stale wakeups"],
            "simulatedJobStates": False, "runs": results,
        }
        target.parent.mkdir(parents=True, exist_ok=True)
        with target.open("x") as stream:
            json.dump(report, stream, indent=2)
            stream.write("\n")


if __name__ == "__main__":
    main()

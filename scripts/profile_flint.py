"""Collect opt-in local Flint timings and Go profiles without external application data."""
import argparse
import json
import math
import os
from pathlib import Path
import platform
from statistics import median
import subprocess
import tempfile


GO = os.environ.get("GO", "go")
NPM = os.environ.get("NPM", "npm")
WEB = "examples/starter/web"


def environment(samples):
    env = os.environ.copy()
    keep = {"FLINT_TEST_REDIS_SOCKET", "FLINT_TEST_BROWSER_ASSETS_READY", "FLINT_TEST_STARTER_BIN"}
    for key in list(env):
        if key.startswith(("FLINT_TEST_", "FLINT_BENCH_", "FLINT_PROFILE_")) and key not in keep:
            del env[key]
    env.update(GOWORK="off", DB_WRITE_URL="", DB_READ_HOSTS="", FLINT_AUTH_MAILER="",
               FLINT_REALTIME="false", FLINT_SSO_ISSUER="", MAIL_MAILER="log", QUEUE_CONNECTION="sync",
               FLINT_PROFILE_SAMPLES=str(samples))
    return env


def go_profile(group, package, tests, env, work, out, measurements, status):
    print(f"Profiling {group}", flush=True)
    command = [GO, "test", "-mod=readonly", "-count=1", "-json", "-run", f"^({tests})$",
               "-o", str(work / (group + ".test")), "-cpuprofile", str(out / (group + ".cpu.pprof")),
               "-memprofile", str(out / (group + ".heap.pprof")), package]
    result = subprocess.run(command, env=env, stdout=subprocess.PIPE, text=True)
    for line in result.stdout.splitlines():
        message = json.loads(line).get("Output", "").strip()
        if result.returncode:
            if message and "FLINT_PROFILE " not in message:
                print(message)
            continue
        if "FLINT_PROFILE_STATUS " in message:
            name, value = message.split("FLINT_PROFILE_STATUS ", 1)[1].split()
            status[name] = value
        elif "FLINT_PROFILE " in message:
            name, *fields = message.split("FLINT_PROFILE ", 1)[1].split()
            row = {}
            for field in fields:
                key, value = field.split("=")
                if key.endswith("_ns"):
                    row[key[:-3] + "_ms"] = int(value) / 1_000_000
                else:
                    row[key] = json.loads(value)
            measurements.setdefault(name, []).append(row)
    result.check_returncode()
    for kind in ("cpu", "heap"):
        if not (out / f"{group}.{kind}.pprof").stat().st_size:
            raise SystemExit(f"Missing {group} {kind} profile")


def clients(env, work, measurements):
    print("Profiling browser visits", flush=True)
    if env.get("FLINT_TEST_BROWSER_ASSETS_READY") != "1":
        subprocess.run([NPM, "--prefix", WEB, "run", "build"], env=env, check=True)
    if not env.get("FLINT_TEST_STARTER_BIN"):
        binary = str(work / "starter")
        subprocess.run([GO, "-C", "examples/starter", "build", "-o", binary, "."], env=env, check=True)
        env["FLINT_TEST_STARTER_BIN"] = binary
    env.update(FLINT_TEST_BUNDLE_PROFILE="1", FLINT_PROFILE_OUTPUT=str(work))
    subprocess.run([NPM, "--prefix", WEB, "run", "test:browser", "--", "--output", str(work / "browser")],
                   env=env, check=True)
    for client in ("react", "vue"):
        data = json.loads((work / (client + ".json")).read_text())
        for page in ("login-ru", "login-en", "list", "form"):
            measurements[f"client/{client}/{page}"] = data[page]


def summarize(rows):
    summary = {"count": len(rows)}
    for metric in rows[0]:
        values = sorted(row[metric] for row in rows)
        summary[metric] = {"median": median(values), "p95": values[math.ceil(len(values) * .95) - 1]}
    return summary


def validate(group, samples, data, status):
    expected = []
    if group in ("all", "server"):
        expected += [f"http/list/{mode}/{rows}/{phase}" for mode in ("plain", "per-check", "once")
                     for rows in (1, 25, 100) for phase in ("cold", "warm")]
        expected += ["http/related/edit", "http/related/save"]
        if status.get("redis") == "measured":
            expected += ["redis/ping", "redis/publish"]
        elif status.get("redis") not in ("not-configured", "unavailable"):
            raise SystemExit("Missing Redis status")
        else:
            # An interrupted series cannot represent the configured sample count.
            data.pop("redis/ping", None)
            data.pop("redis/publish", None)
    if group in ("all", "import"):
        expected += [f"import/sqlite/{mode}/{step}" for mode in ("regular", "batched")
                     for step in ("preview", "apply")]
    for name in set(expected) | set(data):
        if len(data.get(name, [])) != samples:
            raise SystemExit(f"Incomplete samples for {name}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--only", choices=("all", "server", "import", "client"), default="all")
    parser.add_argument("--samples", type=int, default=os.environ.get("FLINT_PROFILE_SAMPLES", "20"))
    args = parser.parse_args()
    if args.samples < 1:
        parser.error("--samples must be positive")
    env = environment(args.samples)
    parent = os.environ.get("FLINT_REPORT_DIR") or None
    if parent:
        Path(parent).mkdir(parents=True, exist_ok=True)
    out = Path(tempfile.mkdtemp(dir=parent, prefix="flint-profile-")).resolve()
    print("Report directory", out, flush=True)
    status = {}
    data = {}
    git_status = subprocess.check_output(["git", "--no-optional-locks", "status", "--porcelain"])
    report = {"commit": subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip(),
              "dirty": bool(git_status),
              "platform": platform.system(), "architecture": platform.machine(),
              "go": subprocess.check_output([GO, "version"], text=True).strip(),
              "gomaxprocs": env.get("GOMAXPROCS", "automatic"),
              "group": args.only, "samples": args.samples, "status": status}
    with tempfile.TemporaryDirectory(prefix="flint-profile-work-") as tmp:
        work = Path(tmp).resolve()
        if args.only in ("all", "server"):
            go_profile("server", ".", "TestListPolicyProfile|TestHTTPProfile|TestRedisProfile",
                       env, work, out, data, status)
            print("Redis", status.get("redis", "unknown"), flush=True)
        if args.only in ("all", "import"):
            go_profile("import", "./benchmarks", "TestImportVersionTimings",
                       dict(env, FLINT_MEASURE_IMPORT="1"), work, out, data, status)
        if args.only in ("all", "client"):
            clients(env, work, data)
    validate(args.only, args.samples, data, status)
    report["measurements"] = {name: summarize(rows) for name, rows in sorted(data.items())}
    (out / "samples.json").write_text(json.dumps(data, indent=2) + "\n")
    (out / "summary.json").write_text(json.dumps(report, indent=2) + "\n")
    print("Profile saved in", out)


if __name__ == "__main__":
    main()

"""Measure a scoped order list on fresh, local PostgreSQL and MySQL servers."""
import json
import os
from pathlib import Path
import platform
import subprocess
import tempfile
from urllib.parse import urlsplit

from fixture_env import fixture_environment
from profile_flint import GO, summarize
from upgrade_database import databases


CASES = ("first", "deep", "simple", "cursor", "seller", "search")


def run(engine, binary, samples):
    print(f"Measuring {engine}", flush=True)
    with databases(engine) as create:
        db = create("flint_orders")
        version = db.sql("SELECT VERSION()")
        env = dict(fixture_environment(), FLINT_PROFILE_ORDERS_URL=db.url, FLINT_PROFILE_SAMPLES=str(samples))
        result = subprocess.run([binary, "-test.run=^TestOrderListProfile$", "-test.v", "-test.timeout=15m"],
                                env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        if result.returncode:
            details = result.stdout.replace(db.url, "[fixture]").replace(urlsplit(db.url).password, "[redacted]")
            raise SystemExit("\n".join(s for s in details.splitlines() if "FLINT_ORDERS " not in s))
    data = {}
    for line in result.stdout.splitlines():
        if "FLINT_ORDERS " not in line:
            continue
        row = json.loads(line.split("FLINT_ORDERS ", 1)[1])
        series = row["series"]
        if series in data or len(row["samples"]) != samples:
            raise SystemExit(f"Unexpected sample count for {series}")
        expected = {"page", "sellers"}
        if series.split("/")[-1] not in ("simple", "cursor"):
            expected.add("count")
        if set(row["plans"]) != expected:
            raise SystemExit(f"Missing query for {series}")
        for query in row["plans"].values():
            if engine == "postgres":
                query["plan"] = json.loads(query["plan"])[0]
                if "Execution Time" not in query["plan"]:
                    raise SystemExit(f"Missing execution data for {series}")
            elif "actual time=" not in query["plan"]:
                raise SystemExit(f"Missing execution data for {series}")
        data[series] = {"summary": summarize(row["samples"]), "samples": row["samples"], "plans": row["plans"]}
        metrics = data[series]["summary"]
        print(f"{series:18} p95 {metrics['wallNs']['p95']/1e6:7.2f} ms  "
              f"{metrics['allocatedBytes']['p95']/1024:7.1f} KiB  {metrics['queries']['p95']} SQL")
    if set(data) != {phase + "/" + case for phase in ("primary", "composite") for case in CASES}:
        raise SystemExit(f"Incomplete {engine} profile")
    return {"server": version, "series": data}


def main():
    samples = int(os.environ.get("FLINT_PROFILE_SAMPLES", "40"))
    if samples <= 0:
        raise SystemExit("FLINT_PROFILE_SAMPLES must be positive")
    parent = os.environ.get("FLINT_REPORT_DIR") or None
    if parent:
        Path(parent).mkdir(parents=True, exist_ok=True)
    out = Path(tempfile.mkdtemp(dir=parent, prefix="flint-orders-")).resolve()
    print("Report directory", out, flush=True)
    report = {
        "commit": subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip(),
        "dirty": bool(subprocess.check_output(["git", "--no-optional-locks", "status", "--porcelain"])),
        "platform": platform.system(), "architecture": platform.machine(),
        "go": subprocess.check_output([GO, "version"], text=True).strip(),
        "orders": 100000, "offset": 5000, "samples": samples,
    }
    with tempfile.TemporaryDirectory(prefix="flint-orders-bin-") as work:
        binary = str(Path(work).resolve() / "orders.test")
        subprocess.run([GO, "test", "-mod=readonly", "-c", "-o", binary, "./benchmarks"],
                       env=fixture_environment(), check=True)
        for engine in ("postgres", "mysql"):
            report[engine] = run(engine, binary, samples)
    (out / "orders.json").write_text(json.dumps(report, indent=2) + "\n")


if __name__ == "__main__":
    main()

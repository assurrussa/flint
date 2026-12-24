"""Produce one statement profile for the public Flint package across Go modules."""
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile

from go_modules import SHARED_DB_ADAPTER, ensure_unfiltered, root_package_split, worker_count
from release_modules import ADAPTER_DIRS

GO = os.environ.get("GO", "go")
PACKAGE = "github.com/assurrussa/flint"
MODULES = (".", "examples/starter", *ADAPTER_DIRS)


def environment(mode):
    env = dict(os.environ, GOWORK="off")
    ensure_unfiltered(env)
    if mode == "root":
        for key in list(env):
            if key.startswith(("FLINT_TEST_", "FLINT_BENCH_")) or key in ("DB_WRITE_URL", "DB_READ_HOSTS"):
                del env[key]
        return env
    required = [f"FLINT_TEST_IMPORT_{kind}_{driver}_URL"
                for kind in ("MIXED", "SHARED") for driver in ("POSTGRES", "MYSQL")]
    required += ["FLINT_TEST_RBAC_FANOUT_PRIMARY_URL", "FLINT_TEST_RBAC_FANOUT_STALE_URL",
                 "FLINT_TEST_REDIS_SOCKET"]
    missing = [key for key in required if not env.get(key)]
    if missing:
        sys.exit("Missing disposable coverage fixtures: " + ", ".join(missing))
    if env["FLINT_TEST_RBAC_FANOUT_PRIMARY_URL"] == env["FLINT_TEST_RBAC_FANOUT_STALE_URL"]:
        sys.exit("RBAC fanout requires two distinct PostgreSQL databases")
    with socket.socket(socket.AF_UNIX) as probe:
        probe.settimeout(3)
        probe.connect(env["FLINT_TEST_REDIS_SOCKET"])
    return env


def collect_slice(module, targets, env, profile, pkg_parallel=1):
    cmd = [GO, "test", "-json", "-count=1", f"-p={pkg_parallel}", "-mod=readonly", "-covermode=atomic",
           "-run=.", "-skip=", "-short=false",
           "-coverpkg=" + PACKAGE, "-coverprofile=" + str(profile), *targets]
    print("Testing", module, flush=True)
    last = {}
    passed = 0
    skipped = []
    redis_fanout = False
    with subprocess.Popen(cmd, cwd=module, env=env, stdout=subprocess.PIPE, text=True) as proc:
        for line in proc.stdout:
            event = json.loads(line)
            test = event.get("Test")
            name = event.get("Package", "") + "/" + (test or "")
            action = event["Action"]
            if action in ("output", "build-output"):
                msg = event["Output"].strip()
                if msg and not msg.startswith(("--- SKIP:", "--- FAIL:")):
                    last[name] = msg
            if action == "fail" or action == "build-fail":
                print(name, last.get(name, "failed"), file=sys.stderr)
            if action == "pass" and test and "/" not in test:
                passed += 1
            if action == "skip" and test:
                skipped.append({"test": name, "reason": last.get(name, "skipped")})
            if test == "TestRedisFanoutBetweenProcesses" and action == "pass":
                redis_fanout = True
        if proc.wait():
            sys.exit(f"Go checks failed in {module}")
    local_blocks = Counter()
    with profile.open() as data:
        if next(data).strip() != "mode: atomic":
            sys.exit("Unexpected coverage mode")
        for line in data:
            block, hits = line.rsplit(" ", 1)
            if block.rsplit("/", 1)[0] != PACKAGE:
                sys.exit("Unexpected coverage package")
            local_blocks[block] += int(hits)
    return module, passed, skipped, redis_fanout, local_blocks


def collect_all(mode, env, work, report, blocks):
    workers = worker_count(env, cap=6)
    if mode == "root":
        pkg_p = 2 if workers > 1 else 1
        module, passed, skipped, redis_fanout, local_blocks = collect_slice(
            ".", (".", "./e2etest"), env, work / "root.cover", pkg_parallel=pkg_p,
        )
        if not passed:
            sys.exit(f"No top-level tests passed in {module}")
        report["modules"][module] = {"passedTopLevel": passed, "skipped": skipped}
        report["redisFanout"] = report["redisFanout"] or redis_fanout
        blocks.update(local_blocks)
        return

    if workers <= 1:
        for index, module in enumerate(MODULES):
            mod, passed, skipped, redis_fanout, local_blocks = collect_slice(
                module, ("./...",), env, work / f"module-{index}.cover", pkg_parallel=1,
            )
            if not passed:
                sys.exit(f"No top-level tests passed in {mod}")
            report["modules"][mod] = {"passedTopLevel": passed, "skipped": skipped}
            report["redisFanout"] = report["redisFanout"] or redis_fanout
            blocks.update(local_blocks)
        return

    shared, disjoint = root_package_split(GO, env)
    pkg_p = max(2, min(3, workers)) if env.get("FLINT_INNER_WORKERS") else max(2, (os.cpu_count() or 4) // 3)

    def run_shared_chain():
        results = [collect_slice(".", shared, env, work / "root-shared.cover", pkg_parallel=1)]
        results.append(collect_slice(SHARED_DB_ADAPTER, ("./...",), env, work / "authhub.cover", pkg_parallel=1))
        return results

    tasks = [run_shared_chain]
    if disjoint:
        tasks.append(lambda: [collect_slice(".", disjoint, env, work / "root-disjoint.cover", pkg_parallel=pkg_p)])
    for index, module in enumerate(MODULES[1:]):
        if module == SHARED_DB_ADAPTER:
            continue
        tasks.append(
            lambda m=module, i=index: [collect_slice(m, ("./...",), env, work / f"mod-{i}.cover", pkg_parallel=pkg_p)]
        )

    with ThreadPoolExecutor(max_workers=min(workers, len(tasks))) as pool:
        futures = [pool.submit(task) for task in tasks]
        grouped = [future.result() for future in futures]

    per_module = {}
    for batch in grouped:
        for mod, passed, skipped, redis_fanout, local_blocks in batch:
            entry = per_module.setdefault(mod, {"passedTopLevel": 0, "skipped": []})
            entry["passedTopLevel"] += passed
            entry["skipped"].extend(skipped)
            report["redisFanout"] = report["redisFanout"] or redis_fanout
            blocks.update(local_blocks)
    for mod in MODULES:
        entry = per_module.get(mod)
        if not entry or not entry["passedTopLevel"]:
            sys.exit(f"No top-level tests passed in {mod}")
        report["modules"][mod] = entry


def source_digest():
    """Identify the measured package separately from the tests exercising it."""
    digest = hashlib.sha256()
    for path in sorted(Path(".").glob("*.go")):
        if not path.name.endswith("_test.go"):
            digest.update(path.name.encode() + b"\0")
            digest.update(hashlib.sha256(path.read_bytes()).digest())
    return digest.hexdigest()


def statements(blocks, target):
    # Keys already contain the file, source range and NumStmt. A shared block
    # contributes its weight once regardless of how many suites exercised it.
    files = {}
    covered = total = 0
    for block, hits in sorted(blocks.items()):
        location, weight = block.rsplit(" ", 1)
        name, span = location.removeprefix(PACKAGE + "/").rsplit(":", 1)
        stats = files.setdefault(name, {"covered": 0, "total": 0, "missed": 0, "uncoveredBlocks": []})
        count = int(weight)
        total += count
        stats["total"] += count
        if hits:
            covered += count
            stats["covered"] += count
        elif count:
            stats["missed"] += count
            stats["uncoveredBlocks"].append({"range": span, "numStmt": count})
    required = (target * total + 99) // 100
    return {"covered": covered, "total": total, "missed": total - covered,
            "targetPercent": target, "required": required, "meetsTarget": covered >= required,
            "files": files}


def revision():
    return subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()


def verify_sources(report):
    if revision() != report["commit"]:
        sys.exit("Git revision changed during the coverage run")
    if source_digest() != report["sourceSHA256"]:
        sys.exit("Root Go sources changed during the coverage run")


def main(mode):
    env = environment(mode)
    parent = os.environ.get("FLINT_REPORT_DIR") or None
    if parent:
        Path(parent).mkdir(parents=True, exist_ok=True)
    out = Path(tempfile.mkdtemp(dir=parent, prefix="flint-coverage-")).resolve()
    report = {"mode": mode, "package": PACKAGE, "redisFanout": False, "modules": {},
              "dirty": bool(subprocess.check_output(["git", "--no-optional-locks", "status", "--porcelain"])),
              "commit": revision()}
    report["sourceSHA256"] = source_digest()
    blocks = Counter()
    with tempfile.TemporaryDirectory(prefix="flint-profiles-") as tmp:
        collect_all(mode, env, Path(tmp), report, blocks)
    if not blocks or (mode == "all" and not report["redisFanout"]):
        sys.exit("Incomplete coverage run")
    verify_sources(report)
    stats = statements(blocks, 85 if mode == "root" else 92)
    report["statements"] = stats
    profile = out / "root.cover"
    with profile.open("w") as f:
        print("mode: atomic", file=f)
        for block, count in sorted(blocks.items()):
            print(block, count, file=f)
    for flag, name in (("-func", "functions.txt"), ("-html", "coverage.html")):
        subprocess.run([GO, "tool", "cover", flag, str(profile), "-o", str(out / name)],
                       env=env, check=True)
    verify_sources(report)
    report["total"] = (out / "functions.txt").read_text().splitlines()[-1].split()[-1]
    (out / "summary.json").write_text(json.dumps(report, indent=2) + "\n")
    print("Root package coverage", report["total"], f'{stats["covered"]}/{stats["total"]}', out)
    if not stats["meetsTarget"]:
        sys.exit(f'{mode}: need {stats["required"]} covered statements for {stats["targetPercent"]}%')


if __name__ == "__main__":
    main(sys.argv[1])

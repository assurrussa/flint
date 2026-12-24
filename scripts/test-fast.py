"""Run the in-process Go suite without inheriting app credentials or SQL fixtures."""
import json
import os
import subprocess
import sys
import time

from fixture_env import fixture_environment
from go_modules import CHECK_MODULES, GO, ROOT, ensure_unfiltered, execute_tasks, selected_modules, worker_count
from release_modules import CORE


# The executable examples exercise actual client bundles. In particular the
# starter links the complete host, CLI, browser and worker fixtures. Its unit
# subpackages remain in discovery. E2E and profiling need the same full setup.
FULL = {CORE + '/' + package for package in (
    'e2etest', 'benchmarks', 'examples/starter', 'examples/laravel-driver',
    'examples/laravel-resource', 'examples/minimal',
)}
FLAGS = ['-mod=readonly', '-tags=flintfast']


def packages(module, env):
    if module not in ('.', 'examples/starter'):
        return ['./...']
    output = subprocess.check_output([GO, '-C', module, 'list', *FLAGS, '-f',
                                      '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}',
                                      './...'], cwd=ROOT, env=env, text=True)
    selected = [name for name in output.splitlines() if name and name not in FULL]
    if not selected:
        raise SystemExit(f'{module}: no Go unit packages')
    return selected


def check(module, paths, env):
    start = time.monotonic()
    result = subprocess.run([GO, '-C', module, 'test', *FLAGS, '-short', '-json', *paths],
                            cwd=ROOT, env=env, text=True, stdout=subprocess.PIPE)
    expected = set(paths) - {'./...'}
    passed, cached, successful, full, skipped = set(), set(), set(), set(), set()
    output = []
    for line in result.stdout.splitlines():
        event = json.loads(line)
        package, test = event.get('Package'), event.get('Test')
        action = event['Action']
        if 'Output' in event:
            msg = event['Output']
            output.append(msg)
            if test and msg.rstrip().endswith(': full suite'):
                full.add((package, test))
            if not test and msg.rstrip().endswith('(cached)'):
                cached.add(package)
        if action == 'pass':
            if not test:
                passed.add(package)
            else:
                successful.add((package, test))
        if action == 'skip' and test:
            skipped.add((package, test))
    # Go reports PASS for a parent even when every subtest skipped. Count
    # each successful top-level test once only if it has a passing leaf.
    parents = set()
    for pkg, name in successful | skipped:
        while '/' in name:
            name = name.rsplit('/', 1)[0]
            parents.add((pkg, name))
    ordinary = successful & {(pkg, name.split('/', 1)[0]) for pkg, name in successful - parents}
    unexpected = sorted(f'{pkg}.{test}' for pkg, test in skipped - full)
    missing = sorted(expected - passed)
    if result.returncode or missing or unexpected or not ordinary:
        reason = ', '.join(missing + unexpected) or 'no successful tests or Go failed'
        return 1, ''.join(output) + f'{module}: {reason}\n'
    elapsed = 'cached' if passed <= cached else f'{time.monotonic() - start:.2f}s'
    return 0, f'  {module if module != "." else "core":<28} {elapsed:>7}  {len(ordinary)} passed\n'


def fast(env):
    modules = selected_modules(os.environ, CHECK_MODULES)
    workers = min(worker_count(os.environ, cap=4), len(modules))
    # Keep independent module graphs and Go's dependency-aware result cache.
    # A go.work would change version selection for the adapters under test.
    env.setdefault('GOMAXPROCS', str(max(2, (os.cpu_count() or 2) // max(1, workers))))
    tasks = [(mod, lambda m=mod: check(m, packages(m, env), env)) for mod in modules]
    return execute_tasks(tasks, workers)


def analytics_boundary(env):
    go = os.environ.get("GO", "go")
    module = "github.com/assurrussa/flint/integrations/analytics"
    graph = subprocess.check_output([go, "list", "-mod=readonly", "-deps", "./...", "./examples/minimal"],
                                    env=env, text=True)
    if any(line.startswith((module, "google.golang.org/api/")) for line in graph.splitlines()):
        sys.exit("Core or minimal imports analytics dependencies")
    exports = subprocess.check_output([go, "-C", "integrations/analytics", "list", "-mod=readonly",
                                       "-export", "-deps", "-f", "{{.ImportPath}}|{{.Name}}|{{.Export}}", "./..."],
                                      env=env)
    api = json.loads(subprocess.check_output([go, "run", "-mod=readonly", "./internal/apicheck"],
                                             input=exports, env=env))
    if module not in api:
        sys.exit("Analytics API missing")
    for name, symbols in api.items():
        if name == module or name.startswith(module + "/"):
            for provider in ("google.golang.org/api/", "cloud.google.com/go/", "github.com/spatie/", "golang.org/x/oauth2"):
                if provider in json.dumps(symbols):
                    sys.exit("Analytics public API exposes " + provider)


if __name__ == "__main__":
    environment = fixture_environment()
    ensure_unfiltered(environment)
    if sys.argv[1:] == ["--boundary-only"]:
        analytics_boundary(environment)
    elif len(sys.argv) > 1:
        sys.exit("Usage: test-fast.py [--boundary-only]")
    else:
        sys.exit(fast(environment))

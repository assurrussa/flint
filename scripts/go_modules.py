"""Run Go test, vet, and lint targets concurrently across disjoint modules and packages."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import subprocess
import sys

from release_modules import ADAPTER_DIRS, CORE

ROOT = Path(__file__).resolve().parents[1]
GO = os.environ.get('GO', 'go')
TEST_MODULES = ('.', 'examples/starter', *ADAPTER_DIRS)
CHECK_MODULES = ('.', 'examples/starter', *ADAPTER_DIRS, 'examples/health')

# Packages in the root module that share FLINT_TEST_{ADMIN,RESOURCE,IMPORT}_*
# disposable SQL fixtures and therefore must not execute concurrently with each
# other or with integrations/authhub (which also uses FLINT_TEST_ADMIN_*).
SHARED_DB_PACKAGES = (
    CORE + '/e2etest',
    CORE + '/internal/adminauth',
    CORE + '/internal/rbacsql',
    CORE + '/internal/laravelmodel',
    CORE + '/internal/importing',
)
SHARED_DB_ADAPTER = 'integrations/authhub'


def worker_count(env, cap=6):
    if env.get('FLINT_TEST_SERIAL') == '1':
        return 1
    override = env.get('FLINT_INNER_WORKERS', '')
    if override.isdecimal() and int(override) >= 1:
        return min(cap, int(override))
    cpus = os.cpu_count() or 1
    return min(cap, max(2, cpus // 2))


def split_go_flags(flags):
    """Match cmd/internal/quoted.Split, including adjacent fields and literal backslashes."""
    spaces = ' \t\r\n'
    pos = 0
    while pos < len(flags):
        if flags[pos] in spaces:
            pos += 1
        elif flags[pos] in ("'", '"'):
            end = flags.find(flags[pos], pos + 1)
            if end == -1:
                raise SystemExit('Unterminated quote in GOFLAGS')
            yield flags[pos + 1:end]
            pos = end + 1
        else:
            start = pos
            while pos < len(flags) and flags[pos] not in spaces:
                pos += 1
            yield flags[start:pos]


def ensure_unfiltered(env):
    """Check effective settings, including flags persisted by go env -w."""
    flags = subprocess.check_output([GO, 'env', 'GOFLAGS'], cwd=ROOT, env=env, text=True)
    for flag in split_go_flags(flags):
        name = flag.split('=', 1)[0].lstrip('-').removeprefix('test.')
        if name in {'run', 'skip', 'short', 'list', 'exec', 'tags', 'bench', 'fuzz', 'c', 'n'}:
            raise SystemExit(f'GOFLAGS -{name} can change test selection. Run the suite without filters.')


def root_package_split(go=GO, env=None):
    """Split root module packages into shared-DB (serial) and disjoint (parallel) sets."""
    output = subprocess.check_output([go, 'list', './...'], cwd=ROOT, env=env, text=True)
    packages = [line.strip() for line in output.splitlines() if line.strip()]
    shared_set = set(SHARED_DB_PACKAGES)
    shared = [pkg for pkg in packages if pkg in shared_set]
    disjoint = [pkg for pkg in packages if pkg not in shared_set]
    return shared, disjoint


def run_step(cmd, cwd, env):
    proc = subprocess.run(cmd, cwd=cwd, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    return proc.returncode, proc.stdout


def execute_tasks(tasks, workers):
    """Run independent (label, fn) tasks up to workers concurrency and replay logs in order."""
    if workers <= 1 or len(tasks) <= 1:
        results = [(label, fn()) for label, fn in tasks]
    else:
        with ThreadPoolExecutor(max_workers=min(workers, len(tasks))) as pool:
            futures = [(label, pool.submit(fn)) for label, fn in tasks]
            results = [(label, future.result()) for label, future in futures]
    failed = False
    for _label, (rc, output) in results:
        if output:
            sys.stdout.write(output)
            if not output.endswith('\n'):
                sys.stdout.write('\n')
        sys.stdout.flush()
        if rc != 0:
            failed = True
    return 1 if failed else 0


def selected_modules(env, allowed=CHECK_MODULES):
    raw = env.get('FLINT_MODULES', '').strip()
    if not raw:
        return allowed
    requested = [item.strip() for item in raw.split(',') if item.strip()]
    invalid = [mod for mod in requested if mod not in allowed]
    if not requested or invalid:
        raise SystemExit(f'Invalid FLINT_MODULES entries: {", ".join(invalid or [raw])}')
    wanted = set(requested)
    return tuple(mod for mod in allowed if mod in wanted)


def cmd_vet(env, workers):
    tasks = []
    for mod in selected_modules(env, CHECK_MODULES):
        cmd = [GO, 'vet', './...'] if mod == '.' else [GO, '-C', mod, 'vet', './...']
        tasks.append((mod, lambda c=cmd: run_step(c, ROOT, env)))
    return execute_tasks(tasks, workers)


def cmd_lint(env, workers):
    linter = os.environ.get('GOLANGCI_LINT', 'golangci-lint')
    linter_cmd = str(Path(linter).resolve()) if '/' in linter else linter
    cpus = os.cpu_count() or 1
    config_root = str((ROOT / '.golangci.yml').resolve())
    modules = selected_modules(env, CHECK_MODULES)
    single_conc = max(2, min(8, cpus // 2)) if env.get('FLINT_INNER_WORKERS') else max(4, min(10, cpus - 2))
    sub_conc = max(2, min(4, cpus // 4))
    tasks = []
    for mod in modules:
        cwd = ROOT if mod == '.' else ROOT / mod
        cmd = [linter_cmd, 'run', '--allow-parallel-runners']
        conc = single_conc if len(modules) == 1 or mod == '.' else sub_conc
        if mod != '.':
            cmd += ['--config', config_root, f'--concurrency={conc}']
        else:
            cmd += [f'--concurrency={conc}']
        if mod in ('.', 'examples/starter'):
            cmd.append('-v')
        cmd += ['--timeout=10m', './...']
        tasks.append((mod, lambda c=cmd, d=cwd: run_step(c, d, env)))
    # Bound concurrent golangci-lint instances to stay well within host RAM.
    return execute_tasks(tasks, min(workers, 2))


def cmd_test(env, workers):
    tasks = []
    for mod in TEST_MODULES:
        cmd = [GO, '-C', mod, 'test', '-count=1', './...']
        tasks.append((mod, lambda c=cmd: run_step(c, ROOT, env)))
    return execute_tasks(tasks, workers)


def cmd_test_integration_db(env, workers):
    shared, disjoint = root_package_split(GO, env)
    if workers <= 1:
        tasks = [('.', lambda: run_step([GO, 'test', '-count=1', '-p=1', './...'], ROOT, env))]
        for mod in TEST_MODULES[1:]:
            tasks.append((mod, lambda m=mod: run_step([GO, '-C', m, 'test', '-count=1', '-p=1', './...'], ROOT, env)))
        return execute_tasks(tasks, 1)

    pkg_p = str(max(2, min(4, workers)))

    def run_shared_chain():
        rc1, out1 = run_step([GO, 'test', '-count=1', '-p=1', *shared], ROOT, env)
        rc2, out2 = run_step([GO, '-C', SHARED_DB_ADAPTER, 'test', '-count=1', '-p=1', './...'], ROOT, env)
        return (rc1 or rc2), out1 + out2

    tasks = [('root-shared+authhub', run_shared_chain)]
    if disjoint:
        tasks.append(('root-disjoint', lambda: run_step([GO, 'test', '-count=1', f'-p={pkg_p}', *disjoint], ROOT, env)))
    for mod in TEST_MODULES[1:]:
        if mod == SHARED_DB_ADAPTER:
            continue
        tasks.append((mod, lambda m=mod: run_step([GO, '-C', m, 'test', '-count=1', f'-p={pkg_p}', './...'], ROOT, env)))
    return execute_tasks(tasks, workers)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('command', choices=('vet', 'lint', 'test', 'test-integration-db'))
    args = parser.parse_args()
    env = dict(os.environ)
    ensure_unfiltered(env)
    workers = worker_count(env)
    dispatch = {
        'vet': cmd_vet,
        'lint': cmd_lint,
        'test': cmd_test,
        'test-integration-db': cmd_test_integration_db,
    }
    return dispatch[args.command](env, workers)


if __name__ == '__main__':
    raise SystemExit(main())

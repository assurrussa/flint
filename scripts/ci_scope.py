"""Select optional Linux checks for the tree under test. Fail open to more tests."""
import os
import re
import subprocess

from release_modules import ADAPTER_DIRS, CORE, DEPENDENCIES

INTEGRATION_MODULES = (*ADAPTER_DIRS, 'examples/health')


def _reverse_integration_deps():
    prefix = CORE + '/'
    reverse = {mod: set() for mod in INTEGRATION_MODULES}
    for owner, deps in DEPENDENCIES.items():
        if not owner.startswith(prefix):
            continue
        owner_dir = owner.removeprefix(prefix)
        if owner_dir not in reverse:
            continue
        for dep in deps:
            if not dep.startswith(prefix):
                continue
            dep_dir = dep.removeprefix(prefix)
            if dep_dir in reverse:
                reverse[dep_dir].add(owner_dir)
    return reverse


REVERSE_INTEGRATION_DEPS = _reverse_integration_deps()


def changed_paths(base):
    if not re.fullmatch(r'[0-9a-f]{40}', base) or base == '0' * 40:
        return []
    # PRs test the merge tree against its first parent. Pushes can span
    # several commits, so a shallow checkout may not include the old tip.
    result = subprocess.run(['git', 'diff', '--no-renames', '--name-only', '-z', base, 'HEAD', '--'],
                            stdout=subprocess.PIPE)
    if result.returncode:
        return []
    return [os.fsdecode(p) for p in result.stdout.split(b'\0') if p]


def _add_with_dependents(integrations, mod):
    pending = [mod]
    while pending:
        current = pending.pop()
        if current in integrations:
            continue
        integrations.add(current)
        pending.extend(REVERSE_INTEGRATION_DEPS.get(current, ()))


def scope(paths):
    def doc(path):
        return path.endswith('.md') or path.startswith(('docs/', 'site/', 'reference/', 'maintainers/'))

    def embedded_ui(path):
        return path.startswith(('ui/scaffold/', 'ui/src/native/'))

    def starter_web_go(path):
        return path.startswith('examples/starter/web/') and path.endswith(('.go', 'go.mod', 'go.sum'))

    common = not paths or any(p == 'Makefile' or p.startswith('.github/workflows/') for p in paths)
    scripts = common or any(p.startswith(('scripts/', 'ui/tools/', 'ui/package', 'testdata/release/'))
                            or (p.startswith('examples/starter/web/') and p.endswith('.sh')) for p in paths)
    # The release regression suite opens all four real SDK archives.
    assets = scripts or any(p.startswith(('ui/', 'examples/starter/web/')) or p in ('LICENSE', '.npmrc')
                            for p in paths)
    docs = common or any(doc(p) or p == 'context7.json' or p.startswith(
        ('testdata/docs/', 'scripts/context7', 'scripts/test_context7')) for p in paths)

    go_core = False
    go_starter = False
    integrations = set()

    def select_all_go():
        nonlocal go_core, go_starter
        go_core = True
        go_starter = True
        integrations.update(INTEGRATION_MODULES)

    if common:
        select_all_go()
    else:
        for p in paths:
            if (doc(p) or p in ('context7.json', '.npmrc', 'LICENSE')
                    or p.startswith(('testdata/release/', 'testdata/datagrid/', 'testdata/panel-request/'))
                    or (p.startswith('ui/') and not embedded_ui(p))
                    or (p.startswith('examples/starter/web/') and not starter_web_go(p))):
                continue
            if p == '.golangci.yml' or p.startswith('scripts/') or embedded_ui(p):
                select_all_go()
            elif p.startswith('examples/starter/'):
                go_starter = True
            elif p.startswith('examples/health/'):
                integrations.add('examples/health')
            elif p.startswith('integrations/'):
                parts = p.split('/')
                mod = '/'.join(parts[:2]) if len(parts) >= 2 else ''
                if mod in INTEGRATION_MODULES:
                    _add_with_dependents(integrations, mod)
                    go_starter = True
                else:
                    select_all_go()
            else:
                select_all_go()

    go_integrations = ','.join(mod for mod in INTEGRATION_MODULES if mod in integrations)
    return dict(
        go_core=go_core,
        go_starter=go_starter,
        go_integrations=go_integrations,
        assets=assets,
        scripts=scripts,
        docs=docs,
    )


if __name__ == '__main__':
    for name, value in scope(changed_paths(os.getenv('BASE_SHA', ''))).items():
        rendered = str(value).lower() if isinstance(value, bool) else value
        print(f'{name}={rendered}')

"""Select optional Linux checks for the tree under test. Fail open to more tests."""
import os
import re
import subprocess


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


def scope(paths):
    def doc(path):
        return path.endswith('.md') or path.startswith(('docs/', 'site/', 'reference/', 'maintainers/'))

    common = not paths or any(p == 'Makefile' or p.startswith('.github/workflows/') for p in paths)
    scripts = common or any(p.startswith(('scripts/', 'ui/tools/', 'ui/package', 'testdata/release/'))
                            or (p.startswith('examples/starter/web/') and p.endswith('.sh')) for p in paths)
    # The release regression suite opens all four real SDK archives.
    assets = scripts or any(p.startswith(('ui/', 'examples/starter/web/')) or p in ('LICENSE', '.npmrc')
                            for p in paths)
    docs = common or any(doc(p) or p == 'context7.json' or p.startswith(
        ('testdata/docs/', 'scripts/context7', 'scripts/test_context7')) for p in paths)
    return dict(code=assets or any(not doc(p) for p in paths), scripts=scripts, assets=assets, docs=docs)


if __name__ == '__main__':
    for name, selected in scope(changed_paths(os.getenv('BASE_SHA', ''))).items():
        print(f'{name}={str(selected).lower()}')

"""Build the independent host outside the Flint module and check its SQLite files."""
from contextlib import closing
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys


def build(work):
    env = dict(os.environ, GOWORK='off')
    root = Path.cwd()
    for source in ('go.sum', 'testdata/office/main.go', 'examples/minimal/preview.go'):
        shutil.copy(root / source, work)

    def go(*args):
        return subprocess.check_output([env.get('GO', 'go'), *args], cwd=work, env=env, text=True)

    go('mod', 'init', 'example.test/office')
    module = 'github.com/assurrussa/flint'
    go('mod', 'edit', f'-require={module}@v0.0.0', f'-replace={module}={root}')
    deps = go('list', '-mod=mod', '-deps', '.').splitlines()
    if any(pkg.startswith(module + '/examples/starter') for pkg in deps):
        raise RuntimeError('Independent host imports the Starter')
    go('build', '-mod=readonly', '-o', 'office', '.')


def main(mode, work):
    if mode == 'prepare':
        build(work)
    elif mode != 'verify':
        raise ValueError('Expected prepare or verify')
    for client in ('react', 'vue'):
        for base in ('admin', 'office'):
            path = work / f'{client}-{base}.sqlite'
            with closing(sqlite3.connect(path)) as db:
                if mode == 'prepare':
                    db.executescript("""
                        CREATE TABLE office_articles (id INTEGER PRIMARY KEY, summary TEXT, revision INTEGER);
                        INSERT INTO office_articles VALUES (1, 'First draft', 1);
                    """)
                    continue
                tables = db.execute("SELECT name FROM sqlite_master WHERE type='table'").fetchall()
                saved = db.execute('SELECT summary, revision FROM office_articles').fetchall()
                if tables != [('office_articles',)] or saved != [('Я' * 299 + '🚲!', 3)]:
                    raise RuntimeError(f'Unexpected schema, text or revision for {client}/{base}')
                print(f'Independent office {client}/{base} passed')


if __name__ == '__main__':
    main(sys.argv[1], Path(sys.argv[2]).resolve())

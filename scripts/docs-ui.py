"""Compile the documentation examples against the shipped React and Vue SDKs."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import shutil
import subprocess
import tempfile
from threading import Thread

root = Path(__file__).resolve().parents[1]
ui = root / 'ui'


def build(work, output, source):
    examples = source / 'testdata/docs/ui'
    # Use the project's pinned peer dependencies. The app resolves Flint itself
    # only from the two consumer archives extracted into its own node_modules.
    (work / 'node_modules').symlink_to((ui / 'node_modules').resolve(), target_is_directory=True)
    app = work / 'app'
    shutil.copytree(examples, app)
    for client in ('react', 'vue'):
        target = app / 'node_modules' / '@assurrussa' / ('flint-' + client)
        target.mkdir(parents=True)
        subprocess.run(['tar', '-xf', source / f'ui/sdk/flint-{client}.tgz', '-C', target, '--strip-components=1'],
                       check=True)
    tools = ui / 'node_modules/.bin'
    subprocess.run([tools / 'vue-tsc', '--noEmit', '-p', 'tsconfig.json'], cwd=app, check=True)
    print('Type checked the React and Vue examples against both SDK archives.')
    for client, entry in [('react', 'main.tsx'), ('vue', 'main.ts')]:
        (app / 'index.html').write_text((examples / 'index.html').read_text().replace('ENTRY', entry))
        subprocess.run([tools / 'vite', 'build', '--base', './', '--outDir', work / 'dist' / client, '--emptyOutDir'],
                       cwd=app, check=True)
        if output:
            shutil.copytree(work / 'dist' / client, output / client)


def browser_check(work):
    handler = partial(SimpleHTTPRequestHandler, directory=str(work / 'dist'))
    with ThreadingHTTPServer(('127.0.0.1', 0), handler) as server:
        thread = Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            origin = f'http://127.0.0.1:{server.server_port}'
            subprocess.run(['node', root / 'testdata/docs/check-ui.mjs', origin], check=True)
        finally:
            server.shutdown()
            thread.join()


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--source', type=Path, default=root, help='Revision containing the examples and SDK archives')
    parser.add_argument('--output', type=Path, help='Optional directory for fresh react/ and vue/ builds')
    parser.add_argument('--browser', action='store_true', help='Check both examples with Chromium')
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='flint.docs-ui-') as folder:
        work = Path(folder).resolve()
        build(work, args.output, args.source.resolve())
        if args.browser:
            browser_check(work)

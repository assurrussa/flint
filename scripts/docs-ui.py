"""Compile the documentation examples against the shipped React and Vue SDKs."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
from threading import Thread

from sdk_consumers import component_dependencies, check_component_peers, draft_list, exercise

root = Path(__file__).resolve().parents[1]
ui = root / 'ui'


def build(work, output, source):
    examples = source / 'testdata/docs/ui'
    # Use the project's pinned peer dependencies. The app resolves Flint itself
    # only from the shipped archives extracted into its own node_modules.
    (work / 'node_modules').symlink_to((ui / 'node_modules').resolve(), target_is_directory=True)
    app = work / 'app'
    shutil.copytree(examples, app)
    for client in ('react', 'vue'):
        for suffix in ('', '-components'):
            name = 'flint-' + client + suffix
            archive = source / f'ui/sdk/{name}.tgz'
            if suffix and not archive.exists():  # Archived guides predate the standalone packages.
                continue
            target = app / 'node_modules' / '@assurrussa' / name
            target.mkdir(parents=True)
            subprocess.run(['tar', '-xf', archive, '-C', target, '--strip-components=1'], check=True)
    tools = ui / 'node_modules/.bin'
    subprocess.run([tools / 'vue-tsc', '--noEmit', '-p', 'tsconfig.json'], cwd=app, check=True)
    print('Type checked the React and Vue examples against both SDK archives.')
    for client, entry in [('react', 'main.tsx'), ('vue', 'main.ts')]:
        (app / 'index.html').write_text((examples / 'index.html').read_text().replace('ENTRY', entry))
        subprocess.run([tools / 'vite', 'build', '--base', './', '--outDir', work / 'dist' / client, '--emptyOutDir'],
                       cwd=app, check=True)
        if (examples / 'gallery.html').is_file():
            gallery = work / 'dist' / client / 'gallery'
            (app / 'gallery.ts').write_text(f"import {{ mountFlint }} from '@assurrussa/flint-{client}'\nmountFlint()\n")
            subprocess.run([tools / 'vite', 'build', '--config', 'gallery.config.mjs', '--mode', client, '--base', './',
                            '--outDir', gallery], cwd=app, check=True)
            if not (gallery / 'index.html').exists():  # Older guides shipped a single static page.
                shutil.copyfile(examples / 'gallery.html', gallery / 'index.html')
        if output:
            shutil.copytree(work / 'dist' / client, output / client)


def component_app(work, client, minimum):
    """Install in a different application with only its own framework and build tool."""
    examples = root / 'testdata/docs/ui'
    config = json.loads((ui / 'package.json').read_text())
    app = work / client
    app.mkdir(parents=True)
    deps = component_dependencies(app, client, config, minimum)
    name = f'@assurrussa/flint-{client}-components'
    archive = f'flint-{client}-components.tgz'
    shutil.copyfile(ui / 'sdk' / archive, app / archive)
    (app / 'package.json').write_text(json.dumps({'private': True, 'type': 'module', 'dependencies': deps}))
    npm = os.getenv('NPM', 'npm')
    flags = ['--ignore-scripts', '--no-audit', '--no-fund', '--prefer-offline']
    subprocess.run([npm, 'install', *flags, './' + archive], cwd=app, check=True)
    subprocess.run([npm, 'ci', *flags, '--offline'], cwd=app, check=True)
    check_component_peers(app, name, client, deps)
    draft_list(app, client, examples, name, minimum)
    tsconfig = json.loads((examples / 'tsconfig.json').read_text())
    tsconfig['compilerOptions'].update(skipLibCheck=False, allowImportingTsExtensions=False)
    (app / 'tsconfig.json').write_text(json.dumps(tsconfig))
    compiler = 'tsc' if client == 'react' else 'vue-tsc'
    subprocess.run([ui / 'node_modules/.bin' / compiler, '--noEmit', '-p', 'tsconfig.json'], cwd=app, check=True)
    subprocess.run([app / 'node_modules/.bin/vite', 'build', '--base', './', '--outDir', work / 'dist' / client,
                    '--emptyOutDir'], cwd=app, check=True)
    print('PASS components', client, deps[client], 'Vite', deps['vite'], flush=True)


def browser_check(work, report=None, upgrade=False):
    handler = partial(SimpleHTTPRequestHandler, directory=str(work / 'dist'))
    with ThreadingHTTPServer(('127.0.0.1', 0), handler) as server:
        thread = Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            origin = f'http://127.0.0.1:{server.server_port}'
            env = os.environ.copy()
            if report and env.get('FLINT_REPORT_DIR'):
                env['FLINT_REPORT_DIR'] = str(Path(env['FLINT_REPORT_DIR']) / report)
            flags = ['--upgrade'] if upgrade else []
            if report and report.startswith('components-'):
                flags.append('--wizard')
            subprocess.run(['node', root / 'testdata/docs/check-ui.mjs', origin, *flags], env=env, check=True)
            if (work / 'dist/react/gallery').is_dir():
                subprocess.run(['node', root / 'testdata/docs/check-gallery.mjs', origin, work], env=env, check=True)
        finally:
            server.shutdown()
            thread.join()


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--source', type=Path, default=root, help='Revision containing the examples and SDK archives')
    parser.add_argument('--output', type=Path, help='Optional directory for fresh react/ and vue/ builds')
    parser.add_argument('--browser', action='store_true', help='Check both examples with Chromium')
    parser.add_argument('--components', action='store_true', help='Test the standalone archives in clean projects')
    parser.add_argument('--upgrade-report', type=Path, help='Compare installed SDKs from --source to the checkout')
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='flint.docs-ui-') as folder:
        work = Path(folder).resolve()
        if args.upgrade_report:
            result = exercise(work, args.source.resolve(), browser_check)
            args.upgrade_report.write_text(json.dumps(result, indent=2) + '\n')
        elif args.components:
            serial = os.environ.get('FLINT_TEST_SERIAL') == '1'
            def run_tier(name):
                minimum = name == 'minimum'
                if serial:
                    for client in ('react', 'vue'):
                        component_app(work / name, client, minimum)
                else:
                    with ThreadPoolExecutor(max_workers=2) as pool:
                        list(pool.map(lambda c: component_app(work / name, c, minimum), ('react', 'vue')))
                browser_check(work / name, 'components-' + name)
            if serial:
                for name in ('minimum', 'current'):
                    run_tier(name)
            else:
                with ThreadPoolExecutor(max_workers=2) as pool:
                    list(pool.map(run_tier, ('minimum', 'current')))
        else:
            build(work, args.output, args.source.resolve())
            if args.browser:
                browser_check(work)

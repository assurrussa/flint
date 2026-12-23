"""Install the previous archive and upgrade it without changing application code."""
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import threading

from upgrade_client import check_unchanged, installed_package

root = Path(__file__).resolve().parents[1]
npm = os.getenv('NPM', 'npm')
flags = ['--ignore-scripts', '--no-audit', '--no-fund', '--prefer-offline']


def component_dependencies(app, client, config, minimum=False):
    deps = {'vite': '7.3.8' if minimum else config['devDependencies']['vite']}
    if client == 'react':
        deps.update({
            'react': '18.2.0' if minimum else config['dependencies']['react'],
            'react-dom': '18.2.0' if minimum else config['dependencies']['react-dom'],
            '@types/react': '18.3.33' if minimum else config['devDependencies']['@types/react'],
            '@types/react-dom': '18.3.7' if minimum else config['devDependencies']['@types/react-dom'],
        })
    else:
        deps['vue'] = '3.5.0' if minimum else config['dependencies']['vue']
        deps['@vitejs/plugin-vue'] = config['devDependencies']['@vitejs/plugin-vue']
        (app / 'vite.config.mjs').write_text("import vue from '@vitejs/plugin-vue'\nexport default { plugins: [vue()] }\n")

    return deps


def check_component_peers(app, name, client, deps):
    installed = json.loads((app / 'package-lock.json').read_text())['packages']
    package = installed['node_modules/' + name]
    if package.get('dependencies') or set(package.get('peerDependencies', {})) != {client}:
        raise RuntimeError(f'{name} must require only {client}')
    for dep in installed:
        if dep.endswith('node_modules/@assurrussa/flint-' + client) or any(
                part in dep for part in ('@inertiajs/', '@tiptap/', 'tus-js-client')):
            raise RuntimeError(f'Unexpected panel dependency {dep}')
    for dep, version in deps.items():
        if installed['node_modules/' + dep]['version'] != version:
            raise RuntimeError(f'Changed host version for {dep}')


def draft_list(app, client, examples, name, minimum=False):
    entry, component = ('main.tsx', 'DraftList.tsx') if client == 'react' else ('main.ts', 'DraftList.vue')
    for file in [entry, 'preview.css', 'preview.ts']:
        shutil.copyfile(examples / file, app / file)
    (app / 'index.html').write_text((examples / 'index.html').read_text().replace('ENTRY', entry))
    # Old consumer snapshots predate the optional wizard example.
    sources = [component]
    wizard = component.replace('DraftList', 'WizardExample')
    if (examples / wizard).exists():
        sources.append(wizard)
    for filename in sources:
        source = (examples / filename).read_text()
        source = source.replace(f'@assurrussa/flint-{client}-components/', name + '/')
        if minimum:
            source = source.replace(name + '/datagrid', name).replace(name + '/form', name)
        (app / filename).write_text(source)


def prepare(app, client, standalone, source):
    short = 'flint-' + client + ('-components' if standalone else '')
    name = '@assurrussa/' + short
    config = json.loads((source / 'ui/package.json').read_text())
    examples = source / 'testdata/docs/ui'
    if standalone:
        app.mkdir(parents=True)
        peers = component_dependencies(app, client, config)
        dependencies = {**peers, name: 'file:flint-sdk.tgz'}
        (app / 'package.json').write_text(json.dumps(dict(private=True, type='module', dependencies=dependencies)))
        tsconfig = json.loads((examples / 'tsconfig.json').read_text())
        tsconfig['compilerOptions'].update(skipLibCheck=False, allowImportingTsExtensions=False)
        (app / 'tsconfig.json').write_text(json.dumps(tsconfig))
    else:
        shutil.copytree(source / 'ui/scaffold' / client, app)
        pkg_path = app / 'package.json'
        pkg = json.loads(pkg_path.read_text())
        exact = {**config.get('dependencies', {}), **config.get('devDependencies', {})}
        for section in ('dependencies', 'devDependencies'):
            for dep in list(pkg.get(section, {})):
                if dep in exact:
                    pkg[section][dep] = exact[dep]
        pkg['dependencies'][name] = 'file:flint-sdk.tgz'
        pkg_path.write_text(json.dumps(pkg, indent=2) + '\n')
        peers = None
        (app / 'pages').mkdir(exist_ok=True)
        page = 'Analytics.tsx' if client == 'react' else 'Analytics.vue'
        shutil.copyfile(root / 'testdata/first-login/analytics' / page, app / 'pages' / page)
    draft_list(app, client, examples, name)
    shutil.copyfile(root / 'testdata/sdk-consumer/readonly.json', app / 'readonly.json')
    probe = 'Action.tsx' if client == 'react' else 'Action.ts'
    action = (root / 'testdata/sdk-consumer' / probe).read_text()
    if not standalone:
        # The full SDK's root and /build are exercised by its scaffold.
        start, end = action.index('import { DataGrid'), action.index('const rows')
        action = action[:start] + f"import {{ DataGrid }} from '{name}/datagrid'\n\n" + action[end:]
    (app / probe).write_text(action)
    index = app / 'index.html'
    index.write_text(index.read_text().replace('</body>', f'<aside id="probe"></aside>\n'
                                                f'  <script type="module" src="./{probe}"></script>\n</body>'))
    # Use the previous SDK's Vite config for the complete panel. The example
    # exercises /form and /datagrid directly outside its Inertia shell.
    vue = "import vue from '@vitejs/plugin-vue'\nexport default { plugins: [vue()] }\n"
    react = "export default {}\n"
    (app / 'demo.config.mjs').write_text(vue if client == 'vue' else react)
    return name, peers


def host_files(app):
    return {path.relative_to(app).as_posix(): hashlib.sha256(path.read_bytes()).hexdigest()
            for path in app.rglob('*') if path.is_file() and not (
                set(path.relative_to(app).parts) & {'node_modules', 'dist', 'flint-sdk.tgz', 'package-lock.json'})}


def install(app, name, archive, stage):
    contents = archive.read_bytes()
    (app / 'flint-sdk.tgz').write_bytes(contents)
    lock = app / 'package-lock.json'
    if stage == 'after':
        # npm can reuse the previous integrity when the path and version
        # did not change. Invalidate just this package in the disposable host.
        shutil.rmtree(app / 'node_modules')
        data = json.loads(lock.read_text())
        del data['packages']['node_modules/' + name]
        lock.write_text(json.dumps(data))
    if stage == 'after' or not lock.exists():
        subprocess.run([npm, 'install', '--package-lock-only', *flags], cwd=app, check=True)
    subprocess.run([npm, 'ci', *flags], cwd=app, check=True)
    info = installed_package(app, name, contents, stage)
    info['lockSHA256'] = hashlib.sha256(lock.read_bytes()).hexdigest()
    return info


def compile_host(app, client, name, peers, output):
    if peers:
        check_component_peers(app, name, client, peers)
    else:
        for target in ('typecheck:extensions', 'build'):
            subprocess.run([npm, 'run', target], cwd=app, check=True)
        manifest = json.loads((app / 'dist/flint-manifest.json').read_text())
        if manifest['client'] != client or 'Analytics' not in manifest['pages']:
            raise SystemExit('Missing host extension for ' + name)
    compiler = 'tsc' if client == 'react' else 'vue-tsc'
    tools = root / 'ui/node_modules/.bin' if peers else app / 'node_modules/.bin'
    subprocess.run([tools / compiler, '--noEmit', '-p', 'tsconfig.json'], cwd=app, check=True)
    subprocess.run([app / 'node_modules/.bin/vite', 'build', '--config', 'demo.config.mjs', '--base', './',
                    '--outDir', output, '--emptyOutDir'], cwd=app, check=True)


def exercise(work, source, browser):
    serial = os.environ.get('FLINT_TEST_SERIAL') == '1'
    lock = threading.Lock()

    def run_group(standalone):
        group = 'components' if standalone else 'panel'
        hosts = {}
        group_result = {}
        for client in ('react', 'vue'):
            app = work / group / client
            name, peers = prepare(app, client, standalone, source)
            hosts[client] = app, name, peers, host_files(app)
            group_result[name] = {}

        def build_stage(stage, tree):
            build = work / group / stage

            def build_one(client):
                app, name, peers, files = hosts[client]
                archive = tree / 'ui/sdk' / (name.split('/')[1] + '.tgz')
                proof = install(app, name, archive, stage)
                compile_host(app, client, name, peers, build / 'dist' / client)
                check_unchanged(files, host_files(app), name + ' ' + stage)
                proof['sourceSHA256'] = hashlib.sha256(json.dumps(files, sort_keys=True).encode()).hexdigest()
                return name, proof

            if serial:
                for client in ('react', 'vue'):
                    name, proof = build_one(client)
                    group_result[name][stage] = proof
            else:
                with ThreadPoolExecutor(max_workers=2) as pool:
                    for name, proof in pool.map(build_one, ('react', 'vue')):
                        group_result[name][stage] = proof
            return build

        def run_browser(build, stage):
            browser(build, 'upgrade-' + group + '-' + stage, upgrade=True)
            with lock:
                for _, name, _, _ in hosts.values():
                    print('PASS archive', name, stage, 'npm ci, typecheck, build, form, row action, 320px', flush=True)

        before_build = build_stage('before', source)
        if serial:
            run_browser(before_build, 'before')
            after_build = build_stage('after', root)
            run_browser(after_build, 'after')
        else:
            # before_build/dist is immutable once built, so its browser check can overlap
            # with installing and compiling the in-place 'after' upgrade.
            with ThreadPoolExecutor(max_workers=2) as pool:
                before_browser = pool.submit(run_browser, before_build, 'before')
                after_build = build_stage('after', root)
                after_browser = pool.submit(run_browser, after_build, 'after')
                before_browser.result()
                after_browser.result()
        return group_result

    result = {}
    if serial:
        for standalone in (True, False):
            result.update(run_group(standalone))
    else:
        with ThreadPoolExecutor(max_workers=2) as pool:
            for part in pool.map(run_group, (True, False)):
                result.update(part)
    return result

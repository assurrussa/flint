"""Install the committed Flint module into a pristine Laravel Go application."""
import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
import json
import os
from pathlib import Path
import pty
import re
import secrets
import select
import shutil
import socket
import subprocess
import tempfile
import threading
import time
from urllib.error import URLError
from urllib.request import urlopen

from build_flint_assets import build_assets_module
from fixture_env import fixture_environment
from release_candidate import documented_versions
from release_policy import PINS, matches

root = Path(__file__).resolve().parents[1]
fixtures = root / 'testdata/first-login'
template = PINS['template']['commit']
module = 'github.com/assurrussa/flint'
assets_module = 'github.com/assurrussa/flint-assets'
go = os.environ.get('GO', 'go')
npm = os.environ.get('NPM', 'npm')
print_lock = threading.Lock()


def output(*args, **kwargs):
    return subprocess.check_output(args, text=True, **kwargs).strip()


def walkthrough():
    guide = (root / 'docs/installation.md').read_text()
    install = r'^go get ' + re.escape(module) + r'@(v[\d.a-zA-Z-]+)$'
    version, = re.findall(install, guide, re.M)
    if re.findall(install, (root / 'docs/posts-tutorial.md').read_text(), re.M) != [version]:
        raise SystemExit('The posts tutorial must install the documented Flint revision')
    entry, = re.findall(r'```go\n(package main\n.*?)\n```', guide, re.S)
    fixture = (fixtures / 'main.go').read_text().split('package main\n', 1)[1]
    if entry != 'package main\n' + fixture.expandtabs(4).rstrip():
        raise SystemExit('The installation example differs from testdata/first-login/main.go')
    return version, entry + '\n'


def check_adapters(work, env, version):
    guide = (root / 'docs/integrations.md').read_text()
    versions = documented_versions(version, guide)
    expected = {module + '/integrations/' + path.parent.name for path in (root / 'integrations').glob('*/go.mod')}
    if versions.keys() != expected | {module}:
        raise SystemExit('The documented modules differ from the integration directories')
    consumer = work / 'adapters'
    consumer.mkdir()
    # Integration instructions start after installation. Preserve the verified
    # host checksums and keep the optional modules out of the login fixture.
    for name in ('go.mod', 'go.sum'):
        shutil.copyfile(work / 'app' / name, consumer / name)
    for package in sorted(expected):
        # Check the nested module independently so an unreachable proxy or
        # checksum service reports the adapter error, not a missing parent package.
        ref = package + '@' + versions[package]
        subprocess.run([go, 'mod', 'download', ref], cwd=consumer, env=env, check=True)
        subprocess.run([go, 'get', ref], cwd=consumer, env=env, check=True)
    for package, pin in versions.items():
        installed = json.loads(output(go, 'list', '-m', '-json', package, cwd=consumer, env=env))
        if installed.get('Replace') or installed['Version'] != pin or not installed.get('Sum'):
            raise SystemExit('Unexpected version or replacement for ' + package)
    subprocess.run([go, 'build', *sorted(expected)], cwd=consumer, env=env, check=True)
    subprocess.run([go, 'mod', 'verify'], cwd=consumer, env=env, check=True)
    print('PASS documented adapter builds', versions)


def stage_assets_repo(work, env, version):
    """Build a standalone flint-assets module repository for local consumer tests."""
    repo = work / 'flint-assets-src'
    build_assets_module(root / 'ui' / 'dist', repo)
    git_env = dict(env, GIT_AUTHOR_NAME='flint', GIT_AUTHOR_EMAIL='flint@example.test',
                   GIT_COMMITTER_NAME='flint', GIT_COMMITTER_EMAIL='flint@example.test',
                   GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull)
    subprocess.run(['git', 'init', '-q'], cwd=repo, env=git_env, check=True)
    subprocess.run(['git', 'add', '-A'], cwd=repo, env=git_env, check=True)
    subprocess.run(['git', 'commit', '-q', '-m', 'Stage flint-assets'], cwd=repo, env=git_env, check=True)
    if re.fullmatch(r'v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?', version):
        subprocess.run(['git', 'tag', version], cwd=repo, env=git_env, check=True)
    return repo


def check_sdks(app, env, docs=False):
    published = docs or os.environ.get('FLINT_RELEASE_MODE', 'local') == 'published'
    guide = (root / 'docs/sdk.md').read_text()
    for client in ('react', 'vue'):
        ui_cmd = ['run', '.', 'flint:install', '--ui', '--force', '--client=' + client]
        if 'flint:install' in guide or 'flint:prepare-ui' in guide:
            subprocess.run([go, *ui_cmd], cwd=app, env=env, check=True)
        else:
            command = [module + '/cmd/flint-ui', '-client', client]
            subprocess.run([go, 'run', *command], cwd=app, env=env, check=True)
        ui = app / 'flint-ui' / client
        if not published:
            pkg_file = ui / 'package.json'
            pkg = json.loads(pkg_file.read_text())
            ui_pkg = json.loads((root / 'ui/package.json').read_text())
            exact = {**ui_pkg.get('dependencies', {}), **ui_pkg.get('devDependencies', {})}
            for section in ('dependencies', 'devDependencies'):
                for dep in list(pkg.get(section, {})):
                    if dep in exact:
                        pkg[section][dep] = exact[dep]
            pkg.setdefault('dependencies', {})['@assurrussa/flint-' + client] = 'file:' + str(root / 'ui/sdk' / f'flint-{client}.tgz')
            pkg_file.write_text(json.dumps(pkg, indent=2) + '\n')
        component = 'Analytics.tsx' if client == 'react' else 'Analytics.vue'
        (ui / 'pages').mkdir(exist_ok=True)
        shutil.copyfile(fixtures / 'analytics' / component, ui / 'pages' / component)

    def build_client_sdk(client):
        ui = app / 'flint-ui' / client
        steps = [['install', '--no-audit', '--no-fund', '--prefer-offline'], ['run', 'typecheck:extensions'], ['run', 'build']]
        for args in steps:
            subprocess.run([npm, *args], cwd=ui, env=env, check=True)
        if not (ui / 'dist/flint-manifest.json').is_file():
            raise SystemExit('Missing custom client manifest for ' + client)
        with print_lock:
            print('PASS documented SDK build', client, flush=True)

    if os.environ.get('FLINT_TEST_SERIAL') == '1':
        for client in ('react', 'vue'):
            build_client_sdk(client)
    else:
        with ThreadPoolExecutor(max_workers=2) as pool:
            for fut in [pool.submit(build_client_sdk, client) for client in ('react', 'vue')]:
                fut.result()


def install(work, app, env, docs):
    source = os.environ.get('FLINT_FIRST_LOGIN_TEMPLATE')
    if not source:
        source = work / 'laravel'
        subprocess.run(['git', 'clone', '--quiet', '--depth=1', '--branch', PINS['template']['tag'],
                        'https://github.com/laravel/go.git', source], check=True)
    # Export the pinned tree even when the optional local template has edits.
    tar = work / 'app.tar'
    subprocess.run(['git', '--no-replace-objects', '-C', source, 'archive', '--output=' + str(tar), template], check=True)
    app.mkdir()
    subprocess.run(['tar', '-xf', tar, '-C', app], check=True)
    print('laravel/go', template, next(line for line in (app / 'go.mod').read_text().splitlines()
                                       if line.startswith('go ')))

    if docs:
        version, entry = walkthrough()
        env.update(GOPROXY='https://proxy.golang.org,direct', GOENV='off', GOPATH=str(work / 'gopath'),
                   GOMODCACHE=str(work / 'mod'), GOFLAGS='-modcacherw -trimpath', GOTOOLCHAIN='local',
                   GOSUMDB='sum.golang.org', GONOSUMDB='none', GOPRIVATE='', GONOPROXY='none',
                   GIT_ALLOW_PROTOCOL='https', GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1')
        print('Installing the documented version', version, 'with an empty GOMODCACHE')
        subprocess.run([go, 'get', module + '@' + version], cwd=app, env=env, check=True)
        subprocess.run([go, 'get', assets_module + '@' + version], cwd=app, env=env, check=True)
        (app / 'main.go').write_text(entry)
        directory = verify_install(app, env, version)
        check_adapters(work, env, version)
        return directory

    # Use Go's canonical module zip and version, including tags if present.
    # Resolve only this checkout. Git's file-only settings live in this one subprocess.
    revision = output('git', 'rev-parse', 'HEAD', cwd=root)
    staging = work / 'staging'
    assets_repo = stage_assets_repo(work, env, os.environ.get('FLINT_RELEASE', ''))
    local = dict(env, GOPROXY='direct', GONOSUMDB=module + ',' + assets_module, GOMODCACHE=str(staging), GOFLAGS='-modcacherw',
                 GIT_ALLOW_PROTOCOL='file', GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull,
                 GIT_CONFIG_COUNT='2',
                 GIT_CONFIG_KEY_0=f'url.{root.as_uri()}.insteadOf',
                 GIT_CONFIG_VALUE_0='https://' + module,
                 GIT_CONFIG_KEY_1=f'url.{assets_repo.as_uri()}.insteadOf',
                 GIT_CONFIG_VALUE_1='https://' + assets_module)
    published = os.environ.get('FLINT_RELEASE_MODE', 'local') == 'published'
    ref = os.environ['FLINT_RELEASE'] if published else revision
    if published and not matches(module, ref):
        raise SystemExit('Core tag does not match the selected release series')
    release = json.loads(output(go, 'mod', 'download', '-json', module + '@' + ref, cwd=work, env=local))
    assets_ref = ref if published else output('git', 'rev-parse', 'HEAD', cwd=assets_repo)
    assets_release = json.loads(output(go, 'mod', 'download', '-json', assets_module + '@' + assets_ref, cwd=work, env=local))
    if release['Origin']['Hash'] != revision:
        raise SystemExit('Local proxy did not resolve the selected commit')
    version = release['Version']
    assets_version = assets_release['Version']
    proxy = staging / 'cache/download'
    cache = Path(output(go, 'env', 'GOMODCACHE', cwd=root)) / 'cache/download'
    env.update(GOPROXY=f"{proxy.as_uri()},{cache.as_uri()}," + env.get('GOPROXY', 'https://proxy.golang.org'),
               GONOPROXY='none', GONOSUMDB=module + ',' + assets_module, GOMODCACHE=str(work / 'mod'),
               GOFLAGS='-modcacherw -trimpath', GOTOOLCHAIN='local')
    if published:
        if version != ref:
            raise SystemExit('Expected the exact release tag')
        # The staged zip is only a witness. Install from outside the checkout.
        env.update(GOPROXY='https://proxy.golang.org,direct', GOENV='off', GOPATH=str(work / 'gopath'),
                   GOSUMDB='sum.golang.org', GONOSUMDB='none', GOPRIVATE='', GIT_ALLOW_PROTOCOL='https',
                   GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1')
    print('Installing', revision, 'with an empty GOMODCACHE')
    shutil.copyfile(fixtures / 'main.go', app / 'main.go')
    # Preserve both sets of reviewed checksums as in the clean upgrade runner.
    # Third-party dependencies absent from both still use Go's checksum DB.
    checksums = set((app / 'go.sum').read_text().splitlines())
    checksums.update((Path(release['Dir']) / 'go.sum').read_text().splitlines())
    (app / 'go.sum').write_text('\n'.join(sorted(checksums)) + '\n')
    subprocess.run([go, 'get', module + '@' + version], cwd=app, env=env, check=True)
    subprocess.run([go, 'get', assets_module + '@' + assets_version], cwd=app, env=env, check=True)
    return verify_install(app, env, version, release)


def verify_install(app, env, version, release=None):
    subprocess.run([go, 'mod', 'tidy'], cwd=app, env=env, check=True)
    subprocess.run([go, 'mod', 'verify'], cwd=app, env=env, check=True)
    installed = json.loads(output(go, 'list', '-m', '-json', module, cwd=app, env=env))
    if installed['Version'] != version or not installed.get('Sum') or not installed.get('GoModSum'):
        raise SystemExit('Expected the exact checksummed Flint version')
    directory = Path(installed['Dir'])
    if release:
        if any(installed[key] != release[key] for key in ('Sum', 'GoModSum')):
            raise SystemExit('The installed module differs from the selected commit')
        assets_installed = json.loads(output(go, 'list', '-m', '-json', assets_module, cwd=app, env=env))
        assets_dir = Path(assets_installed['Dir'])
        for client in ('react', 'vue'):
            manifest_path = assets_dir / client / 'dist' / 'flint-manifest.json'
            if manifest_path.read_bytes() != (root / 'ui' / 'dist' / client / 'flint-manifest.json').read_bytes():
                raise SystemExit('Installed flint-assets client differs from the checkout')
    manifest = json.loads(output(go, 'mod', 'edit', '-json', cwd=app, env=env))
    dependencies = {dep['Path']: dep['Version'] for dep in manifest['Require']}
    if manifest.get('Replace') or dependencies[module] != version or dependencies['go.laravel.com'] != PINS['laravel']:
        raise SystemExit('Unexpected dependency version or local replacement')
    tool = output(go, 'version', cwd=app, env=env)
    graph = output(go, 'list', '-mod=readonly', '-m', module, 'go.laravel.com', cwd=app, env=env)
    if tool.split()[2] != PINS['go'] or graph.splitlines() != [
            module + ' ' + version, 'go.laravel.com ' + PINS['laravel']]:
        raise SystemExit('Unexpected resolved Go, Laravel Go or core version')
    print('Go directive', manifest['Go'], tool, installed['Sum'])
    print(graph)
    if os.environ.get('FLINT_REPORT_DIR'):
        Path(os.environ['FLINT_REPORT_DIR']).mkdir(parents=True, exist_ok=True)
        report = Path(tempfile.mkdtemp(prefix='first-login-', dir=os.environ['FLINT_REPORT_DIR']))
        for name in ('go.mod', 'go.sum'):
            shutil.copyfile(app / name, report / name)
        print('Dependency report', report)
    return directory


@contextmanager
def postgres():
    password = secrets.token_hex(24)
    container = output('docker', 'run', '-d', '--rm', '--pull=never', '-e', 'POSTGRES_PASSWORD',
                       '-p', '127.0.0.1::5432', 'postgres:17-alpine',
                       '-c', 'fsync=off', '-c', 'synchronous_commit=off',
                       env={**os.environ, 'POSTGRES_PASSWORD': password})
    try:
        port = output('docker', 'port', container, '5432').split(':')[-1]
        cmd = ['docker', 'exec', '-i', container, 'psql', '-U', 'postgres', '-qAt', '-v', 'ON_ERROR_STOP=1']
        for _ in range(300):
            ready = subprocess.run(cmd + ['-h', '127.0.0.1'], input='select 1;', text=True, capture_output=True)
            if ready.returncode == 0:
                break
            time.sleep(0.2)
        else:
            raise SystemExit('PostgreSQL startup timed out')
        yield f'postgres://postgres:{password}@127.0.0.1:{port}/', cmd
    finally:
        output('docker', 'stop', '-t', '2', container)


def add_user_flags(app, *flags):
    model = app / 'models/user.go'
    anchor = 'type User struct {'
    source = model.read_text()
    if source.count(anchor) != 1:
        raise SystemExit('Expected a single Laravel User model')
    fields = ''.join(f'\n\t{name} bool `json:"-"`' for name in flags)
    model.write_text(source.replace(anchor, anchor + fields))


def check_browser_one(work, app, env, mode, base, client, password, primary=False):
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        port = str(sock.getsockname()[1])
    url = 'http://127.0.0.1:' + port
    config = dict(env, APP_URL=url, SERVER_HOST='127.0.0.1', SERVER_PORT=port,
                  FLINT_CLIENT=client, FLINT_BASE_PATH=base)
    dist = app / 'flint-ui' / client / 'dist' if mode == 'analytics' else root / 'ui/dist' / client
    manifest = (dist / 'flint-manifest.json').read_text()
    digest = json.loads(manifest)['assetHashes']['app.js']
    server = subprocess.Popen([work / 'site', 'serve'], cwd=app, env=config, stdout=subprocess.DEVNULL)
    try:
        for _ in range(240):
            if server.poll() is not None:
                raise SystemExit('Application startup failed')
            try:
                with urlopen(url + base, timeout=2) as response:
                    if response.status == 200:
                        break
            except (URLError, TimeoutError):
                time.sleep(0.1)
        else:
            raise SystemExit('Panel startup timed out')
        subprocess.run(['node', 'check.mjs', url, base, mode, digest, 'primary' if primary else 'menu'], cwd=work, check=True,
                       env={**os.environ, 'FLINT_TEST_PSQL': env.get('FLINT_TEST_PSQL', '')}, input=password, text=True, timeout=90)
        with print_lock:
            print('PASS', mode, base, client, flush=True)
    finally:
        server.terminate()
        server.wait(timeout=20)


def check_browser(work, app, env, mode, base, directory, password, primary=False, parallel=False):
    bases = (base,) if isinstance(base, str) else tuple(base)
    cases = [(b, c) for b in bases for c in ('react', 'vue')]
    if not parallel or os.environ.get('FLINT_TEST_SERIAL') == '1' or len(cases) == 1:
        for b, client in cases:
            check_browser_one(work, app, env, mode, b, client, password, primary=primary)
        return
    with ThreadPoolExecutor(max_workers=len(cases)) as pool:
        futs = [pool.submit(check_browser_one, work, app, env, mode, b, client, password, primary) for b, client in cases]
        for fut in futs:
            fut.result()


def create_admin(work, app, env, email, password):
    # Laravel disables Secret prompts on pipes. Only stdin needs a terminal.
    reader, terminal = pty.openpty()
    try:
        process = subprocess.Popen([work / 'site', 'flint:admin:create', email],
                                   cwd=app, env=env, stdin=terminal, stderr=subprocess.PIPE)
        try:
            for prompt in (b'Administrator password', b'Repeat the administrator password'):
                transcript = b''
                while prompt not in transcript:
                    if not select.select([process.stderr], [], [], 20)[0]:
                        raise SystemExit('Timed out waiting for administrator password prompt')
                    data = os.read(process.stderr.fileno(), 4096)
                    if not data:
                        raise SystemExit('Missing administrator password prompt')
                    transcript += data
                os.write(reader, (password + '\n').encode())
            if process.wait(timeout=30):
                raise SystemExit('Administrator creation failed')
        finally:
            if process.poll() is None:
                process.kill()
                process.wait()
    finally:
        os.close(reader)
        os.close(terminal)


def test(work, docs):
    app = work / 'app'
    env = fixture_environment()
    directory = install(work, app, env, docs)
    shutil.copy(fixtures / 'check.mjs', work)
    shutil.copy(fixtures / 'social.mjs', work)
    (work / 'node_modules').symlink_to(root / 'examples/starter/web/node_modules')
    password = secrets.token_hex(20)
    with postgres() as (url, psql):
        env.update(APP_ENV='local', APP_DEBUG='false', APP_URL='http://127.0.0.1:8000',
                   APP_KEY='base64:' + base64.b64encode(secrets.token_bytes(32)).decode(),
                   BCRYPT_ROUNDS='4',
                   SESSION_DRIVER='database', DATABASE_URL=url + 'independent')

        def command(*args, project=app, **kwargs):
            return subprocess.run([work / 'site', *args], env=env, cwd=project, text=True,
                                  timeout=60, capture_output=True, **kwargs)

        def migrate(project=app):
            subprocess.run([go, 'build', '-o', work / 'site', '.'], cwd=project, env=env, check=True)
            result = command('migrate', project=project)
            if result.returncode:
                raise SystemExit(result.stderr + result.stdout)

        output(*psql, input='CREATE DATABASE independent; CREATE DATABASE site;')
        migrate()
        for email in ('owner', 'second'):
            create_admin(work, app, env, email + '@example.test', password)
        accounts = output(*psql, 'independent', input='''SELECT email, account_id IS NOT NULL
            FROM flint_admin_accounts LEFT JOIN flint_admin_owners ON account_id = id ORDER BY id;''')
        if accounts.splitlines() != ['owner@example.test|t', 'second@example.test|f']:
            raise SystemExit('Only the first account should be an owner')
        print('PASS two interactive account creations, one initial owner', flush=True)
        check_browser(work, app, env, 'independent', ('/admin', '/office'), directory, password, parallel=True)

        # Install the same posts model with two different, explicit staff policies.
        newsroom = shutil.copytree(app, work / 'newsroom')

        def build_stock_homepage():
            subprocess.run([npm, 'ci', '--no-audit', '--no-fund', '--prefer-offline'], cwd=app, env=fixture_environment(), check=True)
            subprocess.run([npm, 'run', 'build'], cwd=app, env=fixture_environment(), check=True)

        homepage_pool = None
        homepage_fut = None
        if os.environ.get('FLINT_TEST_SERIAL') != '1':
            homepage_pool = ThreadPoolExecutor(max_workers=1)
            homepage_fut = homepage_pool.submit(build_stock_homepage)
        try:
            tutorial = fixtures / 'tutorial'
            command('make:migration', 'create_posts_table', project=newsroom, check=True)
            migration, = (newsroom / 'database/migrations').glob('*_create_posts_table.go')
            shutil.copyfile(tutorial / 'database/migrations/create_posts_table.go', migration)
            shutil.copyfile(tutorial / 'models/post.go', newsroom / 'models/post.go')
            resource = ('flint:make:resource', 'Post', '--model', 'app/models.Post', '--revision-column', 'revision')
            # The published walkthrough uses go run. The candidate must also work
            # as a standalone -trimpath binary without an embedded GOROOT.
            executable = [go, 'run', '.'] if docs else [work / 'site']
            generator_env = dict(env, GOFLAGS='-modcacherw') if docs else env
            for option in ('--suggest', '--fields=title,published'):
                result = subprocess.run([*executable, *resource, option], cwd=newsroom, env=generator_env,
                                        text=True, timeout=180, capture_output=True)
                if result.returncode:
                    raise SystemExit(result.stderr + result.stdout)
                if option == '--suggest' and any(name not in result.stdout for name in ('title', 'published')):
                    raise SystemExit('Missing post columns in the generator suggestions')
            if not (newsroom / 'internal/panel/resources/post_test.go').is_file():
                raise SystemExit('Missing generated resource test')
            subprocess.run([go, 'test', '-count=1', './internal/panel/resources'], cwd=newsroom, env=env, check=True)
            print('PASS generated resource denies unassigned staff', flush=True)
            shutil.copyfile(tutorial / 'posts.go', newsroom / 'posts.go')
            shutil.copyfile(tutorial / 'editor.go', newsroom / 'editor.go')
            main = newsroom / 'main.go'
            main.write_text(main.read_text().replace('flint.Dashboard()', 'flint.Dashboard(), flint.Sidebar(), '
                                                     'flint.CRUD(posts())'))
            migrate(newsroom)
            shutil.copyfile(tutorial / 'publish.go', newsroom / 'publish.go')
            main.write_text(main.read_text().replace('flint.CRUD(posts())', 'flint.CRUD(posts(publishPost()))'))
            migrate(newsroom)
            check_browser(work, newsroom, env, 'posts', '/office', directory, password)
            if output(*psql, 'independent', input='SELECT count(*) FROM posts WHERE published AND deleted_at IS NULL;') != '2':
                raise SystemExit('The two tutorial posts did not survive publication')

            # Build the stock Inertia homepage only after verifying the embedded panel.
            if homepage_fut is not None:
                homepage_fut.result()
            else:
                build_stock_homepage()
        finally:
            if homepage_pool is not None:
                homepage_pool.shutdown(wait=True)
        # The published walkthrough can target a release predating Social Login.
        legacy = docs and not (directory / 'sociallogin').is_dir()
        for source in (fixtures / 'host').glob('*.go'):
            if legacy and source.name in ('social.go', 'social_test.go'):
                continue
            shutil.copyfile(source, app / source.name)
        if legacy:
            entry = app / 'main.go'
            entry.write_text(entry.read_text().replace('siteSignIn(router, panel.URL("/"))',
                                                       'signIn(router, panel.URL("/"), "")'))
        shutil.copyfile(fixtures / 'models/mail.go', app / 'models/mail.go')
        env['DATABASE_URL'] = url + 'site'
        migrate()

        def query(sql):
            return output(*psql, 'site', input=sql)

        add_user_flags(app, 'IsStaff', 'CanManageAccess')
        # Give the real Laravel guard three distinct host accounts and a staff directory.
        query(f'''CREATE EXTENSION pgcrypto;
            ALTER TABLE users ADD is_staff boolean NOT NULL DEFAULT false, ADD can_manage_access boolean NOT NULL DEFAULT false;
            INSERT INTO users (id, name, email, email_verified_at, password, is_staff, can_manage_access,
                               created_at, updated_at)
            SELECT n, label, label || '@example.test', now(), crypt('{password}', gen_salt('bf', 4)), n < 3, n = 1, now(), now()
            FROM (VALUES (1, 'manager'), (2, 'staff'), (3, 'reader')) AS accounts(n, label);''')
        migrate()
        subprocess.run([go, 'test', '-count=1', '-run', '^Test(StaffPolicy|Site.*)$', '-v', '.'], cwd=app,
                       env=dict(env, FLINT_SOCIAL_TEST=str(work / 'social.mjs')), check=True)
        env['FLINT_TEST_PSQL'] = json.dumps(psql + ['site'])
        check_browser(work, app, env, 'host', '/admin', directory, password)

        del env['FLINT_TEST_PSQL']
        add_user_flags(app, 'CanPublish')
        query('''ALTER TABLE users ADD can_publish boolean NOT NULL DEFAULT false;
                 UPDATE users SET can_publish = true WHERE id = 1;''')
        for source in (migration, migration.parent / 'migrations.go'):
            shutil.copyfile(source, app / 'database/migrations' / source.name)
        for source in ('models/post.go', 'posts.go', 'publish.go'):
            shutil.copyfile(tutorial / source, app / source)
        for source in (tutorial / 'site').glob('*.go'):
            shutil.copyfile(source, app / source.name)
        entry = app / 'main.go'
        original = entry.read_text()
        anchor = 'modules := flint.Shell(support(), reports())'
        posts = 'flint.CRUD(posts(publishPost().Primary()))'
        entry.write_text(original.replace(anchor, anchor + f'\n\tmodules = append(modules, {posts})'))
        migrate()
        subprocess.run([go, 'test', '-count=1', '-run', '^TestPublishPost$', '-v', '.'], cwd=app, env=env, check=True)
        check_browser(work, app, env, 'host-posts', '/office', directory, password, primary=True)
        if query('SELECT count(*) FROM posts WHERE published AND deleted_at IS NULL;') != '2':
            raise SystemExit('Unexpected host publications')
        entry.write_text(original)
        migrate()
        check_browser(work, app, env, 'removed', '/office', directory, password, parallel=True)
        if query('SELECT count(*) FROM posts;') != '2':
            raise SystemExit('Disabling the resource changed the posts')

        env['WITH_ACCESS'] = '1'
        result = command('migrate')
        if result.returncode:
            raise SystemExit(result.stderr + result.stdout)
        bootstrap = 'flint:admin:access:bootstrap'
        for namespace, subject in [('laravel', '2'), ('laravel', '3'), ('laravel', '99'), ('other', '1')]:
            result = command(bootstrap, namespace, subject)
            if not result.returncode or 'verify bootstrap target' not in result.stderr:
                raise SystemExit('Expected an ineligible bootstrap target to be rejected')
        if query('SELECT COUNT(*) FROM flint_rbac_members;') != '0':
            raise SystemExit('Denied bootstrap changed the catalogue')
        for _ in range(2):
            command(bootstrap, 'laravel', '1', check=True)
            if query('SELECT generation, (SELECT COUNT(*) FROM flint_rbac_grants) FROM flint_rbac_gen;') != '1|1':
                raise SystemExit('Expected a single committed grant and no change on repeat')
        print('PASS four ineligible targets rejected, one management grant after repeated bootstrap', flush=True)
        check_browser(work, app, env, 'access', ('/admin', '/office'), directory, password, parallel=True)

        # Custom clients are optional. Only build them after the embedded flows.
        del env['WITH_ACCESS']
        check_sdks(app, env, docs=docs)
        shutil.copyfile(fixtures / 'analytics/analytics.go', app / 'analytics.go')
        entry.write_text(original.replace(anchor, anchor + '\n\tmodules = append(modules, analyticsPage(viewSales))'
                                          + '\n\tcfg.ClientFS = os.DirFS("flint-ui/" + string(cfg.Client) + "/dist")'))
        env['FLINT_CLIENT'] = 'react'
        migrate()
        check_browser(work, app, env, 'analytics', '/office', directory, password, parallel=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--docs', action='store_true', help='install the version printed in the guide')
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='flint-login-') as temporary:
        test(Path(temporary).resolve(), args.docs)

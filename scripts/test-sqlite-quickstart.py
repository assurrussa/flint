"""Verify the SQLite Quickstart walkthrough (EN & RU docs) against a fresh Laravel Go app."""
import argparse
from contextlib import suppress
import json
import os
from pathlib import Path
import pty
import re
import secrets
import select
import shutil
import signal
import socket
import subprocess
import tempfile
import time
from urllib.error import URLError
from urllib.parse import urlsplit
from urllib.request import Request, urlopen

from build_flint_assets import build_assets_module
from fixture_env import fixture_environment
from release_candidate import documented_versions
from release_policy import PINS

ROOT = Path(__file__).resolve().parents[1]
FIXTURES = ROOT / 'testdata/first-login'
TEMPLATE_COMMIT = PINS['template']['commit']
MODULE = 'github.com/assurrussa/flint'
ASSETS_MODULE = 'github.com/assurrussa/flint-assets'
GO = os.environ.get('GO', 'go')


def output(*args, **kwargs):
    return subprocess.check_output(args, text=True, **kwargs).strip()


def verify_quickstart_docs():
    """Verify EN & RU quickstart docs agree on SQLite config, bootstrap, main.go, and pins."""
    expected_entry = (FIXTURES / 'main.go').read_text().split('package main\n', 1)[1].expandtabs(4).rstrip()
    expected_main = 'package main\n' + expected_entry

    install_re = r'^go get ' + re.escape(MODULE) + r'@(v[\d.a-zA-Z-]+)$'
    assets_re = r'^go get ' + re.escape(ASSETS_MODULE) + r'@(v[\d.a-zA-Z-]+)$'
    versions = {}

    for label, rel_path, preview_label in (
        ('en', 'docs/installation.md', 'Node.js 24'),
        ('ru', 'docs/ru/installation.md', 'Node.js 24'),
    ):
        text = (ROOT / rel_path).read_text()

        core_matches = re.findall(install_re, text, re.M)
        if len(core_matches) != 1:
            raise SystemExit(f'{rel_path}: expected exactly one {MODULE}@<version> go get line, got {core_matches}')
        core_ver = core_matches[0]
        versions[label] = core_ver

        assets_matches = re.findall(assets_re, text, re.M)
        if assets_matches != [core_ver]:
            raise SystemExit(f'{rel_path}: flint-assets pin {assets_matches} does not match core {core_ver}')

        if preview_label not in text:
            raise SystemExit(f'{rel_path}: local preview prerequisites must list {preview_label}')

        if 'DB_CONNECTION=sqlite' in text or 'DB_DATABASE=database/shop.sqlite' in text:
            raise SystemExit(f'{rel_path}: contains obsolete DB_CONNECTION/DB_DATABASE SQLite settings')

        dotenv_blocks = re.findall(r'```dotenv\n(.*?)\n```', text, re.S)
        if not any(
            'APP_URL=http://127.0.0.1:8000' in block
            and 'DATABASE_URL=sqlite:./database/shop.sqlite' in block
            and 'SESSION_DRIVER=database' in block
            for block in dotenv_blocks
        ):
            raise SystemExit(f'{rel_path}: missing required SQLite dotenv block')

        bootstrap_blocks = re.findall(r'```go\n(package bootstrap\n.*?)\n```', text, re.S)
        if not any(
            '"go.laravel.com/db"' in block
            and '"go.laravel.com/db/postgres"' in block
            and '"go.laravel.com/db/sqlite"' in block
            and 'Drivers: []db.Driver{sqlite.Driver, postgres.Driver}' in block
            for block in bootstrap_blocks
        ):
            raise SystemExit(f'{rel_path}: missing required package bootstrap sqlite.Driver snippet')

        # Check the manual main.go path, independent of the optional CLI scaffold.
        steps = [
            f"git clone --branch {PINS['template']['tag']} --depth 1 https://github.com/laravel/go.git shop",
            'cd shop', 'cp .env.example .env', 'DATABASE_URL=sqlite:./database/shop.sqlite',
            'package bootstrap', 'go mod tidy', 'go run . key:generate',
            f'go get {MODULE}@{core_ver}', f'go get {ASSETS_MODULE}@{core_ver}',
            f'go list -m {MODULE} go.laravel.com', 'package main',
            'mkdir -p database', 'go mod tidy', 'go run . migrate',
            'go run . flint:admin:create owner@example.test', 'SERVER_HOST=127.0.0.1 go run . serve',
        ]
        blocks = re.findall(r'```(?:sh|go|dotenv)\n(.*?)\n```', text, re.S)
        actual = [line for block in blocks for line in block.splitlines() if line in steps]
        if actual[:len(steps)] != steps:
            raise SystemExit(f'{rel_path}: unexpected SQLite quickstart steps or order: {actual[:len(steps)]}')

        main_blocks = re.findall(r'```go\n(package main\n.*?)\n```', text, re.S)
        if len(main_blocks) != 1 or main_blocks[0] != expected_main:
            raise SystemExit(f'{rel_path}: package main block must match testdata/first-login/main.go exactly')

    if versions['en'] != versions['ru']:
        raise SystemExit(f'EN and RU installation docs pin different Flint versions: {versions}')

    core_version = versions['en']
    posts_text = (ROOT / 'docs/posts-tutorial.md').read_text()
    if re.findall(install_re, posts_text, re.M) != [core_version]:
        raise SystemExit('docs/posts-tutorial.md must pin the same Flint version as docs/installation.md')
    if re.findall(assets_re, posts_text, re.M) != [core_version]:
        raise SystemExit('docs/posts-tutorial.md must pin the same flint-assets version')

    setup = ['cp .env.example .env', 'go mod tidy', 'go run . key:generate',
             f'go get {MODULE}@{core_version}', f'go get {ASSETS_MODULE}@{core_version}']
    commands = [line for block in re.findall(r'```sh\n(.*?)\n```', posts_text, re.S)
                for line in block.splitlines() if line in setup]
    if commands[:len(setup)] != setup:
        raise SystemExit('docs/posts-tutorial.md must tidy the SQLite driver before generating the key')

    integrations_en = (ROOT / 'docs/integrations.md').read_text()
    documented_versions(core_version, integrations_en)

    integrations_ru = (ROOT / 'docs/ru/integrations.md').read_text()
    if re.findall(install_re, integrations_ru, re.M) != [core_version]:
        raise SystemExit('docs/ru/integrations.md must pin the same Flint version')
    if re.findall(assets_re, integrations_ru, re.M) != [core_version]:
        raise SystemExit('docs/ru/integrations.md must pin the same flint-assets version')

    print('PASS EN & RU quickstart doc contracts synchronized at', core_version, flush=True)
    return core_version


def stage_assets_repo(work, env):
    """Build a standalone flint-assets module repository in a disposable directory."""
    repo = work / 'flint-assets-src'
    build_assets_module(ROOT / 'ui' / 'dist', repo)
    git_env = dict(
        env,
        GIT_AUTHOR_NAME='flint',
        GIT_AUTHOR_EMAIL='flint@example.test',
        GIT_COMMITTER_NAME='flint',
        GIT_COMMITTER_EMAIL='flint@example.test',
        GIT_CONFIG_NOSYSTEM='1',
        GIT_CONFIG_GLOBAL=os.devnull,
    )
    subprocess.run(['git', 'init', '-q'], cwd=repo, env=git_env, check=True)
    subprocess.run(['git', 'add', '-A'], cwd=repo, env=git_env, check=True)
    subprocess.run(['git', 'commit', '-q', '-m', 'Stage flint-assets'], cwd=repo, env=git_env, check=True)
    return repo


def install_local_modules(work, app, env):
    """Archive laravel/go v0.5.0 and install local Flint + flint-assets without replace."""
    source = os.environ.get('FLINT_FIRST_LOGIN_TEMPLATE')
    if not source:
        source = work / 'laravel'
        subprocess.run(
            ['git', 'clone', '--quiet', '--depth=1', '--branch', PINS['template']['tag'],
             'https://github.com/laravel/go.git', source],
            check=True,
        )
    tar = work / 'app.tar'
    subprocess.run(['git', '--no-replace-objects', '-C', source, 'archive', '--output=' + str(tar), TEMPLATE_COMMIT],
                   check=True)
    app.mkdir()
    subprocess.run(['tar', '-xf', tar, '-C', app], check=True)

    revision = output('git', 'rev-parse', 'HEAD', cwd=ROOT)
    staging = work / 'staging'
    assets_repo = stage_assets_repo(work, env)
    local = dict(
        env,
        GOPROXY='direct',
        GONOSUMDB=MODULE + ',' + ASSETS_MODULE,
        GOMODCACHE=str(staging),
        GOFLAGS='-modcacherw',
        GIT_ALLOW_PROTOCOL='file',
        GIT_CONFIG_NOSYSTEM='1',
        GIT_CONFIG_GLOBAL=os.devnull,
        GIT_CONFIG_COUNT='2',
        GIT_CONFIG_KEY_0=f'url.{ROOT.as_uri()}.insteadOf',
        GIT_CONFIG_VALUE_0='https://' + MODULE,
        GIT_CONFIG_KEY_1=f'url.{assets_repo.as_uri()}.insteadOf',
        GIT_CONFIG_VALUE_1='https://' + ASSETS_MODULE,
    )
    release = json.loads(output(GO, 'mod', 'download', '-json', MODULE + '@' + revision, cwd=work, env=local))
    assets_rev = output('git', 'rev-parse', 'HEAD', cwd=assets_repo)
    assets_release = json.loads(
        output(GO, 'mod', 'download', '-json', ASSETS_MODULE + '@' + assets_rev, cwd=work, env=local)
    )
    if release['Origin']['Hash'] != revision:
        raise SystemExit('Local proxy did not resolve the selected commit')

    proxy = staging / 'cache/download'
    host_gomodcache = Path(output(GO, 'env', 'GOMODCACHE', cwd=ROOT)) / 'cache/download'
    goproxy_parts = [proxy.as_uri()]
    if host_gomodcache.is_dir():
        goproxy_parts.append(host_gomodcache.as_uri())
    goproxy_parts.append(env.get('GOPROXY', 'https://proxy.golang.org,direct'))

    env.update(
        GOPROXY=','.join(goproxy_parts),
        GONOPROXY='none',
        GONOSUMDB=MODULE + ',' + ASSETS_MODULE,
        GOPATH=str(work / 'gopath'),
        GOMODCACHE=str(work / 'mod'),
        GOCACHE=str(work / 'gocache'),
        GOTMPDIR=str(work / 'gotmp'),
        GOFLAGS='-modcacherw -trimpath',
        GOTOOLCHAIN='local',
        GOENV='off',
    )
    for cache_dir in (work / 'gopath', work / 'mod', work / 'gocache', work / 'gotmp'):
        cache_dir.mkdir(parents=True, exist_ok=True)

    version = release['Version']
    assets_version = assets_release['Version']

    # Exercise the original template before installing Flint or replacing main.go.
    # Its own go.mod and go.sum must suffice to resolve the SQLite driver.
    configure_sqlite_app(app)
    subprocess.run([GO, 'mod', 'tidy'], cwd=app, env=env, check=True)
    subprocess.run([GO, 'run', '.', 'key:generate'], cwd=app, env=env, check=True)

    subprocess.run([GO, 'get', MODULE + '@' + version], cwd=app, env=env, check=True)
    subprocess.run([GO, 'get', ASSETS_MODULE + '@' + assets_version], cwd=app, env=env, check=True)
    listed = output(GO, 'list', '-m', MODULE, 'go.laravel.com', cwd=app, env=env)
    if listed.splitlines() != [f'{MODULE} {version}', f"go.laravel.com {PINS['laravel']}"]:
        raise SystemExit(f'Unexpected installed modules: {listed}')

    shutil.copyfile(FIXTURES / 'main.go', app / 'main.go')
    (app / 'database').mkdir(parents=True, exist_ok=True)
    subprocess.run([GO, 'mod', 'tidy'], cwd=app, env=env, check=True)
    subprocess.run([GO, 'mod', 'verify'], cwd=app, env=env, check=True)

    manifest = json.loads(output(GO, 'mod', 'edit', '-json', cwd=app, env=env))
    dependencies = {dep['Path']: dep['Version'] for dep in manifest['Require']}
    expected = {MODULE: version, ASSETS_MODULE: assets_version, 'go.laravel.com': PINS['laravel']}
    if manifest.get('Replace') or not expected.items() <= dependencies.items():
        raise SystemExit('Unexpected dependency version or local replacement in go.mod')

    print('PASS isolated SQLite app resolved without replace:', expected, flush=True)


def configure_sqlite_app(app):
    """Apply the documented SQLite Quickstart edits to the fresh template."""
    env_example = app / '.env.example'
    lines = env_example.read_text().splitlines() if env_example.is_file() else []
    overrides = {
        'APP_ENV': 'local',
        'APP_DEBUG': 'false',
        'APP_URL': 'http://127.0.0.1:8000',
        'DATABASE_URL': 'sqlite:./database/shop.sqlite',
        'SESSION_DRIVER': 'database',
        'BCRYPT_ROUNDS': '4',
    }
    updated = []
    seen = set()
    for line in lines:
        key, sep, _ = line.partition('=')
        if sep and key in overrides:
            updated.append(f'{key}={overrides[key]}')
            seen.add(key)
        else:
            updated.append(line)
    for key, val in overrides.items():
        if key not in seen:
            updated.append(f'{key}={val}')
    (app / '.env').write_text('\n'.join(updated) + '\n')

    bootstrap = app / 'bootstrap/app.go'
    src = bootstrap.read_text()
    if '"go.laravel.com/db/sqlite"' not in src:
        anchor = '"go.laravel.com/db/postgres"'
        if anchor not in src:
            raise SystemExit('Unexpected bootstrap/app.go import layout')
        src = src.replace(anchor, anchor + '\n\t"go.laravel.com/db/sqlite"', 1)
    driver_anchor = 'Drivers:    []db.Driver{postgres.Driver},'
    if driver_anchor not in src:
        driver_anchor = 'Drivers: []db.Driver{postgres.Driver},'
    if driver_anchor not in src:
        raise SystemExit('Unexpected bootstrap/app.go Drivers slice')
    src = src.replace(driver_anchor, 'Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},', 1)
    bootstrap.write_text(src)


def create_admin(app, env, email, password):
    reader, terminal = pty.openpty()
    try:
        process = subprocess.Popen(
            [GO, 'run', '.', 'flint:admin:create', email],
            cwd=app,
            env=env,
            stdin=terminal,
            stderr=subprocess.PIPE,
        )
        try:
            for prompt in (b'Administrator password', b'Repeat the administrator password'):
                transcript = b''
                while prompt not in transcript:
                    if not select.select([process.stderr], [], [], 60)[0]:
                        raise SystemExit('Timed out waiting for administrator password prompt')
                    data = os.read(process.stderr.fileno(), 4096)
                    if not data:
                        raise SystemExit('Missing administrator password prompt')
                    transcript += data
                os.write(reader, (password + '\n').encode())
            if process.wait(timeout=60):
                raise SystemExit('Administrator creation failed')
        finally:
            if process.poll() is None:
                process.kill()
                process.wait()
    finally:
        os.close(reader)
        os.close(terminal)


def check_client_http(app, env, client):
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        port = str(sock.getsockname()[1])
    url = f'http://127.0.0.1:{port}'
    run_env = dict(
        env,
        APP_URL=url,
        SERVER_HOST='127.0.0.1',
        SERVER_PORT=port,
        FLINT_CLIENT=client,
    )
    server = subprocess.Popen(
        [GO, 'run', '.', 'serve'],
        cwd=app,
        env=run_env,
        start_new_session=True,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.PIPE,
    )
    try:
        for _ in range(300):
            if server.poll() is not None:
                stderr = server.stderr.read().decode(errors='replace') if server.stderr else ''
                raise SystemExit(f'Server exited early for {client}: {stderr}')
            try:
                with urlopen(url + '/admin/login', timeout=2) as response:
                    if response.status == 200:
                        break
            except (URLError, TimeoutError):
                time.sleep(0.1)
        else:
            raise SystemExit(f'Server startup timed out for {client}')

        for locale, language in (('en-US', 'en'), ('ru-RU', 'ru')):
            for path in ('/admin', '/admin/login'):
                req = Request(url + path, headers={'Accept-Language': locale})
                with urlopen(req, timeout=5) as response:
                    body = response.read().decode(errors='replace')
                    case = f'{path} ({client}, {locale})'
                    if response.status != 200 or urlsplit(response.geturl()).path != '/admin/login':
                        raise SystemExit(f'{case}: expected login page, got {response.status} {response.geturl()}')
                    if 'data-page=' not in body and 'id="app"' not in body:
                        raise SystemExit(f'{case}: missing Inertia mount')
                    if f'<html lang="{language}"' not in body:
                        raise SystemExit(f'{case}: expected login document language {language}')

        print(f'PASS guest /admin → /admin/login and direct login page HTTP 200 ({client}, en & ru)', flush=True)
    finally:
        # Stop both "go run" and the server binary it starts.
        with suppress(ProcessLookupError):
            os.killpg(server.pid, signal.SIGTERM)
        try:
            server.wait(timeout=20)
        except subprocess.TimeoutExpired:
            with suppress(ProcessLookupError):
                os.killpg(server.pid, signal.SIGKILL)
            server.wait()


def run_check(work):
    verify_quickstart_docs()
    app = work / 'shop'
    env = fixture_environment()
    install_local_modules(work, app, env)

    subprocess.run([GO, 'run', '.', 'migrate'], cwd=app, env=env, check=True)

    db_file = app / 'database/shop.sqlite'
    if not db_file.is_file() or db_file.stat().st_size == 0:
        raise SystemExit('Expected non-empty SQLite database at database/shop.sqlite')

    password = secrets.token_hex(16)
    create_admin(app, env, 'owner@example.test', password)

    for client in ('react', 'vue'):
        doctor_env = dict(env, FLINT_CLIENT=client)
        raw_doctor = output(GO, 'run', '.', 'flint:doctor', '--strict', '--json', cwd=app, env=doctor_env)
        report = json.loads(raw_doctor)
        if not report.get('ok') or report.get('summary', {}).get('fail') != 0 or report.get('summary', {}).get('warn') != 0:
            raise SystemExit(f'flint:doctor --strict failed for {client}: {raw_doctor}')
        info = report.get('info', {})
        if info.get('client') != client or not info.get('independentAuth') or info.get('verifiedAssets', 0) <= 0:
            raise SystemExit(f'Unexpected flint:doctor info for {client}: {info}')
        print(f'PASS flint:doctor --strict --json ({client})', flush=True)

        check_client_http(app, env, client)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--docs-only', action='store_true', help='verify EN and RU doc quickstart contracts only')
    args = parser.parse_args()
    if args.docs_only:
        verify_quickstart_docs()
        return
    with tempfile.TemporaryDirectory(prefix='flint-sqlite-quickstart-') as temporary:
        run_check(Path(temporary).resolve())


if __name__ == '__main__':
    main()

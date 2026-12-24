"""Install the pinned golangci-lint binary from verified archives, with go install fallback."""
import hashlib
import io
import os
from pathlib import Path
import platform
import re
import ssl
import subprocess
import sys
import tarfile
import tempfile
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
PINNED_VERSION = 'v2.15.0'
PINNED_GO_MINOR = (1, 27)
CHECKSUMS = {
    ('darwin', 'amd64'): '767b899a28285e88ded2823d5dcc4bc5ef681173eb2d80f029a7b17ee4ece3b8',
    ('darwin', 'arm64'): 'd1e409481a8ca846c4bc97e781eb5cb1bd5c23353a0b3977a1cbda1b1b6447d5',
    ('linux', 'amd64'): '9b7fe6a6bf6334b98decf8d86b11415ea7889afdabdd1959fdce23af2a9ebcea',
    ('linux', 'arm64'): 'b4d8f17068b35ee6060cc2f69a16fb48740d706fbba81661c318649c114a6998',
}


def detect_platform():
    if sys.platform.startswith('linux'):
        os_name = 'linux'
    elif sys.platform == 'darwin':
        os_name = 'darwin'
    else:
        return None, None
    machine = platform.machine().lower()
    if machine in ('x86_64', 'amd64'):
        arch = 'amd64'
    elif machine in ('arm64', 'aarch64'):
        arch = 'arm64'
    else:
        return None, None
    return os_name, arch


def go_mod_minor(root=ROOT):
    try:
        text = (Path(root) / 'go.mod').read_text(encoding='utf-8')
    except OSError:
        return (999, 0)
    match = re.search(r'^go (\d+)\.(\d+)', text, re.M)
    if not match:
        return (999, 0)
    return int(match.group(1)), int(match.group(2))


def has_matching_binary(binary, version):
    if not binary.is_file() or not os.access(binary, os.X_OK):
        return False
    proc = subprocess.run([str(binary), '--version'], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    return proc.returncode == 0 and version.lstrip('v') in proc.stdout


def _ssl_context():
    if sys.platform == 'darwin':
        paths = ssl.get_default_verify_paths()
        if not paths.cafile and not paths.capath:
            return ssl.create_default_context(cafile='/etc/ssl/cert.pem')
    return None


def download_prebuilt(version, target_dir, os_name, arch, expected_sha256, urlopen=urllib.request.urlopen):
    bare = version.lstrip('v')
    archive_name = f'golangci-lint-{bare}-{os_name}-{arch}'
    url = f'https://github.com/golangci/golangci-lint/releases/download/{version}/{archive_name}.tar.gz'
    kwargs = {'timeout': 60}
    context = _ssl_context()
    if context is not None:
        kwargs['context'] = context
    with urlopen(url, **kwargs) as response:
        data = response.read()
    digest = hashlib.sha256(data).hexdigest()
    if digest != expected_sha256:
        raise SystemExit(
            f'golangci-lint checksum mismatch for {archive_name}.tar.gz: expected {expected_sha256}, got {digest}'
        )
    member_name = f'{archive_name}/golangci-lint'
    with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as archive:
        try:
            member = archive.getmember(member_name)
        except KeyError as error:
            raise SystemExit(f'Missing {member_name} in {archive_name}.tar.gz') from error
        if not member.isfile():
            raise SystemExit(f'Expected regular file for {member_name} in {archive_name}.tar.gz')
        stream = archive.extractfile(member)
        if stream is None:
            raise SystemExit(f'Unable to read {member_name} from {archive_name}.tar.gz')
        content = stream.read()
    target_dir = Path(target_dir)
    target_dir.mkdir(parents=True, exist_ok=True)
    tmp_path = None
    try:
        with tempfile.NamedTemporaryFile(dir=target_dir, delete=False) as tmp:
            tmp_path = Path(tmp.name)
            tmp.write(content)
        os.chmod(tmp_path, 0o755)
        os.replace(tmp_path, target_dir / 'golangci-lint')
        tmp_path = None
    finally:
        if tmp_path is not None and tmp_path.exists():
            tmp_path.unlink()


def install_from_source(go, version, target_dir):
    target_dir = Path(target_dir)
    target_dir.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, GOBIN=str(target_dir.resolve()))
    pkg = f'github.com/golangci/golangci-lint/v2/cmd/golangci-lint@{version}'
    subprocess.run([go, 'install', pkg], env=env, check=True)


def install(env=None, root=ROOT):
    env = os.environ if env is None else env
    version = env.get('GOLANGCI_LINT_VERSION', PINNED_VERSION)
    target_dir = Path(env.get('GOLANGCI_LINT_DIR', str(Path(root) / '.cache/tools/golangci-lint' / version)))
    go = env.get('GO', 'go')
    if has_matching_binary(target_dir / 'golangci-lint', version):
        return 'cached'
    platform_key = detect_platform()
    if (version == PINNED_VERSION and platform_key in CHECKSUMS
            and go_mod_minor(root) <= PINNED_GO_MINOR and env.get('FLINT_LINT_FROM_SOURCE') != '1'):
        download_prebuilt(version, target_dir, platform_key[0], platform_key[1], CHECKSUMS[platform_key])
        return 'prebuilt'
    install_from_source(go, version, target_dir)
    return 'source'


if __name__ == '__main__':
    install()

"""Pass toolchain settings to disposable Flint applications without host app config."""
import os


def fixture_environment(*extra):
    keep = {
        "PATH", "HOME", "USER", "LANG", "TZ", "TMPDIR", "TMP", "TEMP", "XDG_CACHE_HOME",
        "XDG_CONFIG_HOME", "PYTHONPYCACHEPREFIX", "SYSTEMROOT", "SDKROOT", "DEVELOPER_DIR",
        "CC", "CXX", "GOARCH", "GOOS", "GOROOT", "GOPATH", "GOCACHE", "GOMODCACHE",
        "GOLANGCI_LINT_CACHE",
        "GOTMPDIR", "GOMAXPROCS", "GOMEMLIMIT", "GOENV", "GOFLAGS", "GOTOOLCHAIN",
        "GOPROXY", "GONOPROXY", "GOPRIVATE", "GOSUMDB", "GONOSUMDB", "GOAUTH",
        "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy",
        "SSL_CERT_DIR", "SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS", "SSH_AUTH_SOCK", "CI",
        "FLINT_SDK_VERSION", "FLINT_CANDIDATE_RC",
        *extra,
    }
    env = {k: v for k, v in os.environ.items()
           if k in keep or k.startswith(("LC_", "CGO_", "PLAYWRIGHT_", "npm_config_", "NPM_CONFIG_"))}
    env.update(GOWORK="off", CACHE_STORE="memory", FILESYSTEM_DISK="local",
               MAIL_MAILER="log", QUEUE_CONNECTION="sync")
    return env


def real_media_environment(playwright, origin, token, *, managed, secret=""):
    """Give only the supervised Go fixture the new local processor credentials."""
    env = fixture_environment()
    env.update(FLINT_PLAYWRIGHT_PACKAGE=str(playwright), FLINT_TEST_MEDIA_RESIZER_URL=origin,
               FLINT_TEST_MEDIA_RESIZER_TOKEN=token, FLINT_TEST_MANAGED_MEDIA="true" if managed else "false")
    if secret:
        env["FLINT_TEST_MEDIA_RESIZER_WEBHOOK_SECRET"] = secret
    return env

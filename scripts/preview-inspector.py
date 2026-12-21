"""Start a disposable SQL Inspector demo using the Starter browser fixture."""
import argparse
import base64
import os
from pathlib import Path
import secrets
import socket

from fixture_env import fixture_environment


def main():
    ports = {"react": "17821", "vue": "17822"}
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("client", choices=ports)
    client = parser.parse_args().client
    port = os.environ.get("PORT") or ports[client]
    if not (port.isascii() and port.isdecimal() and len(port) <= 5 and 1 <= int(port) <= 65535):
        parser.error("PORT must be a number from 1 to 65535")
    port = int(port)
    os.chdir(Path(__file__).resolve().parents[1] / "examples" / "starter")
    bundle = Path("web/dist/host.js")
    if not bundle.is_file() or not bundle.stat().st_size:
        raise SystemExit("Run make starter-assets first.")
    try:
        with socket.socket() as probe:
            probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            probe.bind(("127.0.0.1", port))
    except OSError as exc:
        raise SystemExit(f"Cannot use 127.0.0.1:{port} ({exc}). Choose another PORT.") from exc

    origin = f"http://127.0.0.1:{port}"
    env = fixture_environment()
    env.update(
        APP_ENV="local", APP_KEY="base64:" + base64.b64encode(secrets.token_bytes(32)).decode(),
        APP_URL=origin, SESSION_DRIVER="database", LOG_LEVEL="error",
        FLINT_CLIENT=client, FLINT_TEST_PORT=str(port), FLINT_BASE_PATH="/panel",
        # Browsers share cookies across ports on the same host.
        SESSION_COOKIE=f"inspector_host_{port}", FLINT_LOCAL_ADMIN_SESSION_SUFFIX=f"inspector-{port}",
        FLINT_INDEPENDENT_AUTH="true", FLINT_ACCESS="true", FLINT_TEST_ADMIN_DIRECTORY="1",
        FLINT_SQL_INSPECTOR="auto", FLINT_TELEMETRY="extended", FLINT_REALTIME="false",
    )
    print(
        f"Starting the disposable {client} demo. Once the server is ready, sign in at {origin}/panel/login?lang=en\n"
        "Test owner: directory-owner@example.test / directory-fixture-password\n"
        f"Open {origin}/panel/demo-orders to inspect queries.\n"
        "Press Ctrl-C to stop and remove the temporary SQLite database.",
        flush=True,
    )
    os.execve("./web/test-server.sh", ["./web/test-server.sh"], env)


if __name__ == "__main__":
    main()

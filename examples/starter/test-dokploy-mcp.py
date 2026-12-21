"""Check the rendered Dokploy services without starting containers or loading .env."""

import itertools
import json
import os
import subprocess


def render(flags):
    env = {key: os.environ[key] for key in ("HOME", "PATH") if key in os.environ}
    env.update(
        APP_URL="https://panel.example.com",
        APP_KEY="fixture-only",
        POSTGRES_PASSWORD="fixture-only",
        FLINT_MCP_TOKEN="must-not-be-forwarded",
        FLINT_MCP_DEV="true",
        FLINT_MCP_DEV_TOKEN="must-not-be-forwarded",
        FLINT_MCP_DEV_TOKEN_SHA256="must-not-be-forwarded",
        **flags,
    )
    data = subprocess.check_output(
        ["docker", "compose", "--env-file", os.devnull, "-p", "flint-test",
         "-f", "compose.dokploy.yaml", "config", "--format", "json"],
        env=env,
    )
    return json.loads(data)["services"]


def check(flags):
    services = render(flags)
    for name, service in services.items():
        values = service.get("environment", {})
        for key in ("FLINT_MCP_TOKEN", "FLINT_MCP_DEV", "FLINT_MCP_DEV_TOKEN", "FLINT_MCP_DEV_TOKEN_SHA256"):
            if key in values:
                raise SystemExit(f"{name} must not receive {key}")
    for name in ("admin", "worker"):
        for key in ("FLINT_MCP", "FLINT_MCP_PROPOSALS"):
            if services[name]["environment"].get(key) != flags.get(key, "false"):
                raise SystemExit(f"{name} does not forward {key} correctly for {flags}")
            if key in services["postgres"]["environment"]:
                raise SystemExit(f"postgres must not receive {key}")


for overrides in ({}, {"FLINT_SQL_INSPECTOR": "orders"}):
    rendered = render(overrides)
    admin = rendered["admin"]["environment"]
    if admin.get("FLINT_SQL_INSPECTOR") != overrides.get("FLINT_SQL_INSPECTOR", "off"):
        raise SystemExit("unexpected SQL inspector mode")
    if admin.get("APP_ENV") != "production" or any(admin.get(k) != "true" for k in ("FLINT_INDEPENDENT_AUTH", "FLINT_ACCESS")):
        raise SystemExit("the deployed starter requires independent Flint login and Access")
    if any("FLINT_SQL_INSPECTOR" in rendered[name]["environment"] for name in ("worker", "postgres")):
        raise SystemExit("SQL inspection must be confined to the HTTP service")


check({})
for local, proposals in itertools.product(("false", "true"), repeat=2):
    check({"FLINT_MCP": local, "FLINT_MCP_PROPOSALS": proposals})


remote = {"FLINT_MCP_REMOTE": "true"}
for setting in ("URL", "ISSUER", "CLIENT_ID", "ACCOUNTS", "INTROSPECTION_URL",
                "INTROSPECTION_CLIENT_ID", "INTROSPECTION_CLIENT_SECRET"):
    remote[f"FLINT_MCP_REMOTE_{setting}"] = f"test-{setting}"

toggles = {"FLINT_MCP_REMOTE", "FLINT_MCP_REMOTE_PROPOSALS"}
for flags in ({}, remote, {**remote, "FLINT_MCP": "true"},
              {**remote, "FLINT_MCP_REMOTE_PROPOSALS": "true"},
              {**remote, "FLINT_MCP_REMOTE_PROPOSALS": "true", "FLINT_MCP": "true"}):
    services = render(flags)
    for key in remote.keys() | toggles:
        default = "false" if key in toggles else ""
        if services["admin"]["environment"].get(key) != flags.get(key, default):
            raise SystemExit(f"admin does not forward {key} correctly")
        if any(key in services[name]["environment"] for name in ("worker", "postgres")):
            raise SystemExit(f"{key} must be confined to the HTTP service")

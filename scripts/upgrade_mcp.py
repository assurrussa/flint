"""Real RC1 personal key, OAuth grant and pending price proposal across Starter builds."""
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess

RC1 = "1737665ca50577ac4b2c343b6eae7456394a874f"


def build_mcp_checkpoint(run, work, revision, source):
    # Overlay only the test. Do not patch either release or its application code.
    # cmd/go indexes overlays by the physical cwd (not macOS's /var symlink).
    directory = (source / "examples/starter").resolve()
    fixture = Path(__file__).resolve().parents[1] / "testdata/upgrade/mcp_upgrade_test.go"
    overlay = work / f"{revision}-mcp-overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(directory / fixture.name): str(fixture)}}))
    run("go", "test", "-c", "-mod=readonly", "-buildvcs=false", "-overlay", overlay,
        "-o", work / f"{revision}-mcp", ".", cwd=directory)


def checkpoint(db):
    # Last-use time can advance on every remote verification.
    common = "id,account_id,security_version,verified_mfa,grant_json,created_at,expires_at,revoked_at"
    local = db.sql(f"SELECT {common},digest FROM flint_mcp_keys ORDER BY id")
    remote = db.sql(f"SELECT {common},client_id,client_key,identity_key FROM flint_mcp_remote_grants ORDER BY id")
    proposal = db.sql("SELECT id,key_id,owner_hash,request_hash,digest,status,payload,created_at,expires_at,purge_at "
                      "FROM flint_mcp_proposals ORDER BY id")
    for grant in (local, remote):
        if len(grant.splitlines()) != 1:
            raise RuntimeError("Expected one RC1 grant per transport")
        created, expires, revoked = grant.split("\t")[5:8]
        if int(expires) - int(created) != 30 * 86400 or revoked != "0":
            raise RuntimeError("RC1 grant lifetime or revocation changed")
    if len(proposal.splitlines()) != 1 or proposal.split("\t")[5] != "pending":
        raise RuntimeError("Repeated request duplicated or changed the RC1 proposal")
    if db.sql("SELECT price FROM demo_products WHERE name='Desk Mat'") != "150000":
        raise RuntimeError("Pending MCP proposal changed the product")
    return local, remote, proposal


class MCPUpgrade:
    def __init__(self, work, env, db):
        self.work = work
        owner = db.sql("SELECT id FROM flint_admin_accounts WHERE email='directory-owner@example.test'")
        self.product = db.sql("SELECT id FROM demo_products WHERE name='Desk Mat'")
        if not owner.isdecimal() or not self.product.isdecimal():
            raise RuntimeError("Missing original account or product for MCP")
        self.settings = dict(
            FLINT_MCP="true", FLINT_MCP_PROPOSALS="true", FLINT_MCP_REMOTE="true", FLINT_MCP_REMOTE_PROPOSALS="true",
            FLINT_MCP_REMOTE_CLIENT_ID="inventory", FLINT_MCP_REMOTE_URL="https://panel.example.test/mcp",
            FLINT_MCP_REMOTE_ISSUER="https://issuer.example.test",
            FLINT_MCP_REMOTE_ACCOUNTS=json.dumps({owner: "upgrade-subject"}),
            FLINT_MCP_REMOTE_INTROSPECTION_URL="https://issuer.example.test/introspect",
            FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_ID="starter",
            FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_SECRET=secrets.token_hex(24),
        )
        self._run(env, db, "previous", seed=True)
        self.original = checkpoint(db)

    def _run(self, env, db, revision, seed=False):
        # The freshly issued key crosses the process boundary in memory only.
        # Keep it out of command lines, environment variables, logs and snapshots.
        local, child = socket.socketpair()
        with local:
            with child:
                if not seed:
                    local.sendall(self._token)
                    local.shutdown(socket.SHUT_WR)
                settings = {**env, **self.settings, "FLINT_MCP_COMMANDS": str(revision == "candidate").lower(),
                            "DATABASE_URL": db.url, "FLINT_UPGRADE_PRODUCT": self.product,
                            "FLINT_UPGRADE_MCP_FD": str(child.fileno()), "FLINT_UPGRADE_MCP_STAGE": "seed" if seed else "replay"}
                subprocess.run([self.work / f"{revision}-mcp", "-test.run=^TestUpgradeMCP$", "-test.timeout=40s"],
                               cwd=env["APP_BASE_PATH"], env=settings, pass_fds=(child.fileno(),), check=True, timeout=50)
            with local.makefile("rb") as stream:
                response = stream.read(128)
            if seed:
                self._token = response
                if not re.fullmatch(rb"flint_mcp_[0-9a-f]{32}\.[A-Za-z0-9_-]{43}", self._token):
                    raise RuntimeError("Original key did not reach the checkpoint")
            elif response != b"verified":
                raise RuntimeError("MCP replay did not run")

    def unchanged(self, db):
        if checkpoint(db) != self.original:
            raise RuntimeError("RC1 key, remote grant or pending proposal changed")

    def replay(self, env, db, revision="candidate"):
        self.unchanged(db)
        self._run(env, db, revision)
        self.unchanged(db)
        print(f"PASS {revision} MCP credentials, effective rights and proposal replay")

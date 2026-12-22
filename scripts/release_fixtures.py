"""Disposable loopback services for one Flint release check. Never reuse a host DSN."""
from contextlib import contextmanager, ExitStack
import select
import socket
import socketserver
import subprocess
import tempfile
import threading

from upgrade_database import databases as sql_databases

# Include optional SQL tests beyond check-go-sql-fixtures. A newly skipped SQL
# test also makes the all-module coverage check fail.
SUITES = """
    ANALYTICS STARTER_ACCESS STARTER_CATALOG ADMIN DORMANT PREFS INBOX OTP RBAC NOTIFYHUB
    INVITE INVITE_DUPLICATE INVITE_WORKFLOW WORKFLOW_MONITOR QUEUE_MONITOR
    QUEUE_CONTROL RESOURCE IMPORT IMPORT_PANEL BACKGROUND_IMPORT OPERATIONS
    MCP MCP_QUEUE MCP_PROPOSALS MCP_REMOTE MCP_REMOTE_PROPOSALS MCP_MIXED_PROPOSALS
    MCP_READ_ONLY_STDIO GRID DIRECTORY RESOURCE_EXAMPLE STARTER_ATTACHMENT
    STARTER_MESSAGE STARTER_PHOTO DOCTOR IMPORT_MIXED IMPORT_SHARED
    WORKFLOW_SUMMARY PREVIEW ROLE_API VIDEO_OUTBOX SECTIONS_REACT SECTIONS_VUE
    ACTION_FORMS_REACT ACTION_FORMS_VUE
""".split()


def docker(*args, **options):
    return subprocess.check_output(['docker', *args], text=True, timeout=60, stderr=subprocess.PIPE, **options).strip()


@contextmanager
def redis():
    container = docker('run', '--rm', '--pull=never', '-d', '-p', '127.0.0.1::6379', 'redis:7-alpine')
    try:
        host, port = docker('port', container, '6379').rsplit(':', 1)
        if host != '127.0.0.1':
            raise RuntimeError('Expected loopback Redis')
        yield int(port)
    finally:
        docker('stop', '-t', '3', container)


class RedisPipe(socketserver.BaseRequestHandler):
    """Expose the disposable Redis over a private Unix socket for the fanout test."""
    def handle(self):
        with socket.create_connection(('127.0.0.1', self.server.port)) as upstream:
            peers = {upstream: self.request, self.request: upstream}
            while True:
                available, _, _ = select.select(list(peers), [], [])
                for conn in available:
                    data = conn.recv(65536)
                    if not data:
                        return
                    peers[conn].sendall(data)


@contextmanager
def databases():
    with ExitStack() as stack:
        postgres = stack.enter_context(sql_databases('postgres', bulk=True))
        mysql = stack.enter_context(sql_databases('mysql', bulk=True))
        port = stack.enter_context(redis())
        sock = stack.enter_context(tempfile.TemporaryDirectory()) + '/r'
        server = stack.enter_context(socketserver.ThreadingUnixStreamServer(sock, RedisPipe))
        server.daemon_threads = True
        server.port = port
        threading.Thread(target=server.serve_forever, daemon=True).start()
        stack.callback(server.shutdown)
        config = {'FLINT_TEST_REDIS_SOCKET': sock, 'FLINT_TEST_LOCKS_REDIS_URL': 'unix://' + sock}
        for index, name in enumerate(['FLINT_TEST'] + ['FLINT_TEST_' + suite for suite in SUITES]):
            db = f'flint_{index}'
            config[name + '_POSTGRES_URL'] = postgres(db, None).url
            config[name + '_MYSQL_URL'] = mysql(db, None).url
        for kind in ('PRIMARY', 'STALE', 'FANOUT_PRIMARY', 'FANOUT_STALE'):
            config['FLINT_TEST_RBAC_' + kind + '_URL'] = postgres('flint_' + kind.lower(), None).url
        yield config

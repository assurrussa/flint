"""Disposable databases for the consumer upgrade. Never use a caller's DSN."""
from contextlib import closing, contextmanager
import os
import secrets
import sqlite3
import subprocess
import time


class SQLite:
    def __init__(self, directory):
        self.path = directory / "starter.sqlite"
        self.url = "sqlite:" + str(self.path)

    def sql(self, statement):
        with closing(sqlite3.connect(self.path.as_uri() + "?mode=rw", uri=True)) as conn:
            with conn:
                rows = conn.execute(statement).fetchall()
        return "\n".join("\t".join(map(str, row)) for row in rows)

    def dump(self, path):
        # Capture committed WAL frames too. Copying the main file may miss them.
        with closing(sqlite3.connect(self.path)) as source, closing(sqlite3.connect(path)) as target:
            source.backup(target)

    def restore(self, path):
        with closing(sqlite3.connect(path)) as source, closing(sqlite3.connect(self.path)) as target:
            source.backup(target)


def docker(*args, **kwargs):
    return subprocess.run(["docker", *args], stdout=subprocess.PIPE, check=True,
                          timeout=60, **kwargs).stdout


class Server:
    def __init__(self, engine, container, port, password):
        self.postgres = engine == "postgres"
        self.container = container
        self.user = "postgres" if self.postgres else "root"
        self.prefix = f"{engine}://{self.user}:{password}@127.0.0.1:{port}/"
        key = "PGPASSWORD" if self.postgres else "MYSQL_PWD"
        self.command = ["exec", "-i", "-e", key, container]
        self.env = dict(os.environ, **{key: password})

    def run(self, *args, **kwargs):
        return docker(*self.command, *args, env=self.env, **kwargs)

    def connect(self, name, **kwargs):
        if self.postgres:
            return self.run("psql", "-XqAt", "-h127.0.0.1", "-U", self.user,
                            "-vON_ERROR_STOP=1", "-F", "\t", name, **kwargs)
        return self.run("mysql", "-h127.0.0.1", "-u", self.user, "--batch", "--raw",
                        "--skip-column-names", name, **kwargs)

    def ready(self):
        self.system = "postgres" if self.postgres else "mysql"
        deadline = time.monotonic() + 60
        while time.monotonic() < deadline:
            try:
                if self.connect(self.system, input=b"SELECT 1;", stderr=subprocess.DEVNULL).strip() == b"1":
                    return
            except subprocess.CalledProcessError:
                pass
            time.sleep(1)
        raise RuntimeError("Database container did not become ready")

    def database(self, name, directory=None):
        if not name.isascii() or not name.replace("_", "").isalnum():
            raise ValueError("Invalid fixture database name")
        self.connect(self.system, input=f"CREATE DATABASE {name};".encode())
        return Database(self, name)


class Database:
    def __init__(self, server, name):
        self.server = server
        self.name = name
        self.url = server.prefix + name + ("?sslmode=disable" if server.postgres else "")

    def sql(self, statement):
        return self.server.connect(self.name, input=(statement + ";").encode()).decode().rstrip("\n")

    def dump(self, path):
        if self.server.postgres:
            data = self.server.run("pg_dump", "-U", self.server.user, "--no-owner", "--no-privileges", self.name)
        else:
            data = self.server.run("mysqldump", "-u", self.server.user, "--single-transaction",
                                   "--no-tablespaces", "--hex-blob", "--set-gtid-purged=OFF", self.name)
        path.write_bytes(data)

    def restore(self, path):
        with path.open("rb") as source:
            self.server.connect(self.name, stdin=source)


@contextmanager
def databases(engine, bulk=False):
    """Use default durability for recovery. Bulk fixtures can opt into faster writes."""
    if engine == "sqlite":
        yield lambda name, directory: SQLite(directory)
        return
    password = secrets.token_hex(24)
    options, flags = (), ()
    if engine == "postgres":
        image, port, key = "postgres:17-alpine", "5432", "POSTGRES_PASSWORD"
        if bulk:
            flags = ("-c", "fsync=off", "-c", "synchronous_commit=off")
    elif engine == "mysql":
        image, port, key = "mysql:8.4", "3306", "MYSQL_ROOT_PASSWORD"
        if bulk:
            options = ("-e", "MYSQL_ROOT_HOST=%")
            flags = ("--table-open-cache=8192", "--table-definition-cache=8192",
                     "--innodb-flush-log-at-trx-commit=2", "--skip-log-bin")
    else:
        raise ValueError("Unsupported engine")
    container = docker("run", "-d", "--pull=never", "--rm", "-e", key,
                       "-p", "127.0.0.1::" + port, *options, image, *flags,
                       env=dict(os.environ, **{key: password})).decode().strip()
    try:
        address = docker("port", container, port + "/tcp").decode().strip()
        host, _, mapped = address.partition(":")
        if host != "127.0.0.1" or not mapped.isdigit():
            raise RuntimeError("Expected a loopback-only database")
        server = Server(engine, container, mapped, password)
        server.ready()
        yield server.database
    finally:
        docker("stop", "-t", "3", container)

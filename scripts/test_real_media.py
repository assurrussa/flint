"""Offline guards for the opt-in processor and its acceptance report."""
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
import io
import os
from pathlib import Path
import subprocess
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch

from fixture_env import fixture_environment, real_media_environment
from real_media import (BROWSER, CLIENTS, PHASES, POLICIES, RECOVERY, STARTER, combine_recovery,
                        expected_cases, require_pass, run_matrix)


def passes(names):
    return subprocess.CompletedProcess([], 0, "".join(f"--- PASS: {name} (1.0s)\n" for name in names))


def recovery_pair(client, policy):
    name = f"{RECOVERY}/{client}/{policy}"
    return [RECOVERY, f"{RECOVERY}/{client}", name] + [name + "/" + phase for phase in PHASES]


class RealMediaTests(unittest.TestCase):
    def test_each_worker_needs_its_own_client_policy_and_all_phases(self):
        rows = []
        for client in CLIENTS:
            for policy in POLICIES:
                pair = client, policy
                names = recovery_pair(*pair)
                confirmed = require_pass(RECOVERY, passes(names), pair)
                rows.append(dict(test=RECOVERY, protocol="per-attempt proof", passed=confirmed))
                for missing in names:
                    result = passes([name for name in names if name != missing])
                    with self.subTest(missing=missing), self.assertRaises(RuntimeError):
                        require_pass(RECOVERY, result, pair)
        self.assertEqual(combine_recovery(rows[::-1])["passed"], expected_cases(RECOVERY)[1:])
        self.assertRaises(RuntimeError, combine_recovery, rows[:-1])
        self.assertRaises(RuntimeError, combine_recovery, [rows[0], *rows[:-1]])
        rows[-1]["passed"].pop()
        self.assertRaises(RuntimeError, combine_recovery, rows)

    def test_matrix_reuses_only_build_and_database_server(self):
        for serial, limit in (("0", 4), ("1", 1)):
            credentials = []
            compiled = []

            def database(name):
                return SimpleNamespace(name=name, sql=Mock(), url=f"postgres://root:test@127.0.0.1:1/{name}")

            @contextmanager
            def service(root, url, signed):
                credentials.append(url)
                yield SimpleNamespace(url="http://127.0.0.1:2", token="local", secret="key" if signed else "",
                                      versions={"ffmpeg": "1.2"})

            def invoke(cmd, **options):
                self.assertEqual(options["cwd"], STARTER)
                if "-c" in cmd:
                    self.assertIn("-race", cmd)
                    compiled.append(cmd[cmd.index("-o") + 1])
                    return passes([])
                self.assertEqual(compiled, [cmd[0]])
                self.assertIn("-test.run=^" + BROWSER + "$", cmd)
                return passes(expected_cases(BROWSER))

            def supervise(env, cwd, server, cmd):
                self.assertEqual(cwd, STARTER)
                self.assertEqual(compiled, [cmd[0]])
                selector, = [value for value in cmd if value.startswith("-test.run=")]
                root, client, policy = selector.removeprefix("-test.run=").split("/")
                self.assertEqual(root, "^" + RECOVERY + "$")
                return passes(recovery_pair(client.strip("^$"), policy.strip("^$")))

            with patch.dict(os.environ, FLINT_TEST_SERIAL=serial, FLINT_CHECK_JOBS="8"), \
                    patch("real_media.ThreadPoolExecutor", wraps=ThreadPoolExecutor) as pool, \
                    patch("real_media.databases") as pg, patch("real_media.worker", service), \
                    patch("real_media.supervised", supervise), patch("real_media.subprocess.run", invoke), \
                    patch("sys.stdout", io.StringIO()):
                pg.return_value.__enter__.return_value = database
                rows, tools = run_matrix(Path("fixture"))
            pg.assert_called_once_with("postgres")
            pool.assert_called_once_with(max_workers=limit)
            self.assertEqual(len(compiled), 1)
            self.assertEqual(len({url.split("@")[1] for url in credentials}), 6)
            self.assertEqual(len({url.split("@")[0] for url in credentials}), 6)
            self.assertNotIn("root:test", str(credentials))
            self.assertEqual([row["test"] for row in rows], [BROWSER, RECOVERY, BROWSER])
            self.assertEqual([row["protocol"] for row in rows], ["per-attempt proof"] * 2 + ["legacy HMAC"])
            self.assertEqual([row["passed"] for row in rows],
                             [expected_cases(name)[1:] for name in (BROWSER, RECOVERY, BROWSER)])
            self.assertEqual(tools, {"ffmpeg": "1.2"})

    def test_only_explicit_processor_uses_the_fixture_secrets(self):
        inherited = {
            "FLINT_TEST_MEDIA_RESIZER_URL": "other", "FLINT_TEST_MEDIA_RESIZER_TOKEN": "other",
            "FLINT_TEST_MEDIA_RESIZER_WEBHOOK_SECRET": "other", "FLINT_TEST_MANAGED_MEDIA": "other",
            "FLINT_TEST_MEDIA_RECOVERY_DIR": "other", "FLINT_TEST_STARTER_VIDEO_DATABASE_URL": "other",
            "FLINT_PLAYWRIGHT_PACKAGE": "other", "FLINT_TEST_PROCESSING_ALL": "other",
        }
        with patch.dict(os.environ, inherited):
            self.assertFalse(inherited.keys() & fixture_environment().keys())
            proof = real_media_environment("browser", "http://127.0.0.1:1222", "disposable", managed=True)
            self.assertEqual({key: proof[key] for key in proof.keys() & inherited.keys()}, {
                "FLINT_PLAYWRIGHT_PACKAGE": "browser", "FLINT_TEST_MEDIA_RESIZER_URL": "http://127.0.0.1:1222",
                "FLINT_TEST_MEDIA_RESIZER_TOKEN": "disposable", "FLINT_TEST_MANAGED_MEDIA": "true",
            })
            signed = real_media_environment("browser", "http://127.0.0.1:1222", "fresh",
                                            managed=False, secret="test-signing")
            self.assertEqual(signed["FLINT_TEST_MEDIA_RESIZER_WEBHOOK_SECRET"], "test-signing")
            self.assertEqual(signed["FLINT_TEST_MANAGED_MEDIA"], "false")

    def test_both_clients_and_each_recovery_phase_must_pass(self):
        def output(test):
            return "".join(f"--- PASS: {test}{suffix} (1.0s)\n" for suffix in ("", "/react", "/vue"))

        self.assertEqual(len(require_pass(BROWSER, subprocess.CompletedProcess([], 0, output(BROWSER)))), 2)
        recovery = output(RECOVERY) + "".join(
            f"--- PASS: {RECOVERY}/{client}/{policy}/{phase} (1.0s)\n"
            for client in CLIENTS for policy in POLICIES for phase in PHASES)
        require_pass(RECOVERY, subprocess.CompletedProcess([], 0, recovery))
        for test, status, text in [
            (BROWSER, 1, output(BROWSER)), (BROWSER, 0, ""),
            (BROWSER, 0, output(BROWSER).replace("/react", "/other")),
            (BROWSER, 0, output(BROWSER).replace(f"PASS: {BROWSER}/vue", f"SKIP: {BROWSER}/vue")),
            (RECOVERY, 0, output(RECOVERY)),
            (RECOVERY, 0, recovery.replace("vue/keep/inflight", "vue/keep/extra")),
        ]:
            with self.assertRaises(RuntimeError):
                require_pass(test, subprocess.CompletedProcess([], status, text))


if __name__ == "__main__":
    unittest.main()

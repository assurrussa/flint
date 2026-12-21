"""Offline guards for the opt-in processor and its acceptance report."""
import os
import subprocess
import unittest
from unittest.mock import patch

from fixture_env import fixture_environment, real_media_environment
from real_media import BROWSER, CLIENTS, PHASES, POLICIES, RECOVERY, require_pass


class RealMediaTests(unittest.TestCase):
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

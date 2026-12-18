"""Regression tests for statement arithmetic. Run with python3 -B scripts/test_coverage.py."""
from collections import Counter
import unittest
from unittest.mock import patch

import coverage as profile


class CoverageTotals(unittest.TestCase):
    def test_changed_checkout_invalidates_coverage_even_when_root_sources_match(self):
        report = {"commit": "a", "sourceSHA256": "before"}
        with patch.object(profile, "revision", return_value="a") as head, \
                patch.object(profile, "source_digest", return_value="before") as digest:
            profile.verify_sources(report)
            head.return_value = "b"
            with self.assertRaisesRegex(SystemExit, "Git revision changed"):
                profile.verify_sources(report)
            head.return_value = "a"
            digest.return_value = "after"
            with self.assertRaisesRegex(SystemExit, "Root Go sources changed"):
                profile.verify_sources(report)

    def test_shared_blocks_and_zero_weight_branches(self):
        shared = profile.PACKAGE + "/a.go:5.3,7.2 2"
        blocks = Counter({shared: 0, profile.PACKAGE + "/b.go:4.3,9.1 3": 0})
        blocks.update({shared: 10, profile.PACKAGE + "/a.go:8.3,8.5 0": 0})
        stats = profile.statements(blocks, 40)
        self.assertEqual((stats["covered"], stats["total"], stats["missed"]), (2, 5, 3))
        self.assertTrue(stats["meetsTarget"])
        self.assertEqual(stats["files"]["a.go"]["uncoveredBlocks"], [])
        self.assertEqual(stats["files"]["b.go"]["uncoveredBlocks"], [{"range": "4.3,9.1", "numStmt": 3}])

    def test_thresholds_use_unrounded_counts(self):
        for target, required in ((85, 1299), (92, 1406)):
            for covered in (required - 1, required):
                blocks = {f"{profile.PACKAGE}/a.go:1.1,2.2 {covered}": 1,
                          f"{profile.PACKAGE}/b.go:1.1,2.2 {1528 - covered}": 0}
                stats = profile.statements(blocks, target)
                self.assertEqual(stats["required"], required)
                self.assertEqual(stats["meetsTarget"], covered == required)


if __name__ == "__main__":
    unittest.main()

"""Run with python -B -m unittest discover -s perf from the repository root."""

import json
import tempfile
import unittest
from pathlib import Path

from report import group, quantile, report, traffic, values


class Metrics(unittest.TestCase):
    def test_percentiles(self):
        turns = list(reversed(range(1, 101)))
        self.assertEqual([quantile(turns, q) for q in (0.5, 0.95, 0.99)], [50, 95, 99])

    def test_bytes_and_failures(self):
        first = {"path": "/api/manga/1/page/0", "bytes": 120, "method": "GET", "status": 200}
        requests = [
            first,
            dict(first, bytes=0, cached=True),
            first,
            dict(first, path="/api/manga/2/page/0", bytes=10, error="abort", canceled=True),
            dict(first, path="/missing", status=404, bytes=4),
        ]
        self.assertEqual(traffic({"requests": requests}), [240, 10, 254, 1, 120, 1, 1])

    def test_reload_only_applies_to_first(self):
        rows = [
            {"reloadMs": 35, "events": [{"kind": "first", "ms": 100}, {"kind": "turn", "ms": 22}]}
        ]
        self.assertEqual(values(rows, "first"), [135])
        self.assertEqual(values(rows, "turn"), [22])

    def test_reference(self):
        baseline = Path(__file__).parent / "baseline/raw.json"
        data = json.loads(baseline.read_text(encoding="utf8"))
        groups = group(data)
        self.assertEqual(len(groups), 20)
        self.assertEqual(set(data["network"]), set(data["profiles"]))
        for profile, net in data["network"].items():
            self.assertIn("stats", net)
            if data["profiles"][profile][-1]:
                self.assertRegex(net["stats"], r"dropped [1-9]")
        for rows in groups.values():
            self.assertEqual(len(rows), data["iterations"])
            for r in rows:
                self.assertEqual(
                    [e["kind"] for e in r["events"]], ["first"] + ["turn"] * 6 + ["rapid", "switch"]
                )
                self.assertTrue(
                    any(t and load and label == "1:Page 1" for label, t, load in r["paints"])
                )
                for e in r["events"]:
                    self.assertLessEqual(e["start"], e["ready"])
                    self.assertLessEqual(e["ready"], e["decoded"])
                    self.assertLessEqual(e["decoded"], e["end"])
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            (directory / "raw.json").write_bytes(baseline.read_bytes())
            report(directory, baseline)
            content = (directory / "report.md").read_text(encoding="utf8")
            self.assertEqual(content.count("|+0.0|+0.0|+0.0|+0.0|"), 20)

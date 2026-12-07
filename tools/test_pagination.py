"""Regression tests for page constraints expressed in upstream OpenAPI descriptions."""

import contextlib
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from openapi import compare, pagination_snapshot
from semantics import pagination_limits


class PaginationTest(unittest.TestCase):
    def test_limit_forms(self):
        cases = (
            ("Allowed values: 1 to 1000", {"minimum": 1, "maximum": 1000}),
            ("Items per page. Default value: `50`, from `1` to `1000`", {"minimum": 1, "maximum": 1000, "default": 50}),
            ("Page size (1..1000, default 50)", {"minimum": 1, "maximum": 1000, "default": 50}),
            ("Number of records to return (1-500)", {"minimum": 1, "maximum": 500}),
            ("Page size. Not set or <= 0 — no limit", {"unlimited": "<=0", "omittedUnlimited": True}),
            ("Maximum number of records (0 = no limit)", {"unlimited": "0"}),
            ("Number of records per page from 0 to 10000; 1000 by default; 0 returns only totalCount",
             {"minimum": 0, "maximum": 10000, "default": 1000, "countOnly": 0}),
        )
        for description, expected in cases:
            with self.subTest(description=description):
                self.assertEqual(pagination_limits("limit", {"description": description}), expected)

    def test_structured_value_has_priority(self):
        self.assertEqual(
            pagination_limits("limit", {"maximum": 500, "description": "Allowed values: 1 to 1000"}),
            {"minimum": 1},
        )
        self.assertEqual(
            pagination_limits("offset", {"description": "Offset. Default value: `0`, non-negative"}),
            {"minimum": 0, "default": 0},
        )

    def test_prose_only_change_is_reported(self):
        def state(maximum):
            schemas = {"Products": {"properties": {
                "limit": {"type": "integer", "description": f"Allowed values: 1 to {maximum}"},
            }}}
            return {"openapi": "3.0.4", "operations": {}, "schemas": {}, "webhooks": {},
                    "pagination": dict(pagination_snapshot(schemas))}

        with tempfile.TemporaryDirectory() as work:
            baseline = Path(work) / "contract.json"
            baseline.write_text(json.dumps(state(1000)), encoding="utf-8")
            output = io.StringIO()
            with patch("openapi.BASELINE", baseline), contextlib.redirect_stdout(output):
                self.assertEqual(compare(state(1000)), 0)
                self.assertEqual(compare(state(500)), 1)
            self.assertIn("~ pagination: Products/properties/limit", output.getvalue())
            self.assertIn("'maximum': 500", output.getvalue())


if __name__ == "__main__":
    unittest.main()

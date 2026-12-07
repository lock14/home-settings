"""Unit tests for tests/lint/lint_docs.py helper functions."""

from __future__ import annotations

from pathlib import Path
import sys
import unittest

REPO_ROOT = Path(__file__).resolve().parents[2]
LINT_DIR = REPO_ROOT / "tests" / "lint"
if str(LINT_DIR) not in sys.path:
    sys.path.insert(0, str(LINT_DIR))

import lint_docs


class TestLintDocsHelpers(unittest.TestCase):
    def test_heading_slugs_and_deduplication(self) -> None:
        md = "# Intro\n\n## Overview\n\n## Overview\n\n```md\n## Ignored\n```\n"
        slugs = lint_docs.collect_markdown_heading_slugs(md)
        self.assertIn("intro", slugs)
        self.assertIn("overview", slugs)
        self.assertIn("overview-1", slugs)
        self.assertNotIn("ignored", slugs)

    def test_inline_code_stripping_and_unmatched_detection(self) -> None:
        cleaned, unmatched = lint_docs.strip_inline_code_and_check("Use `a / b` safely")
        self.assertFalse(unmatched)
        self.assertNotIn("/", cleaned)

        _, unmatched2 = lint_docs.strip_inline_code_and_check("Broken `tick here")
        self.assertTrue(unmatched2)

    def test_stacked_formatting_detection(self) -> None:
        self.assertNotEqual(lint_docs.find_stacked_formatting("Use *`code`* here"), "")
        self.assertEqual(lint_docs.find_stacked_formatting("Use `code` here"), "")


if __name__ == "__main__":
    unittest.main()

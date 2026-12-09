"""Unittest runner emitting machine-readable per-case PASS/FAIL/SKIP lines for test-helper.sh."""

from __future__ import annotations

import os
import sys
from typing import Any
import unittest


def _skip_key_for_reason(reason: str) -> str:
    low = reason.lower()
    for tool in ("tmux", "nvim", "fzf"):
        if tool in low:
            return tool
    return "tool"


class StructuredResult(unittest.TextTestResult):
    """TestResult that emits CASE_PASS/CASE_FAIL/CASE_SKIP markers alongside verbose output."""

    def addSuccess(self, test: unittest.TestCase) -> None:
        super().addSuccess(test)
        self.stream.writeln(f"CASE_PASS:{test.id()}")
        self.stream.flush()

    def addError(self, test: unittest.TestCase, err: Any) -> None:
        super().addError(test, err)
        msg = self.errors[-1][1].strip().splitlines()[-1] if self.errors else "error"
        self.stream.writeln(f"CASE_FAIL:{test.id()}|{msg}")
        self.stream.flush()

    def addFailure(self, test: unittest.TestCase, err: Any) -> None:
        super().addFailure(test, err)
        msg = self.failures[-1][1].strip().splitlines()[-1] if self.failures else "failure"
        self.stream.writeln(f"CASE_FAIL:{test.id()}|{msg}")
        self.stream.flush()

    def addSkip(self, test: unittest.TestCase, reason: str) -> None:
        super().addSkip(test, reason)
        self.stream.writeln(f"CASE_SKIP:{test.id()}|{reason}|{_skip_key_for_reason(reason)}")
        self.stream.flush()


class StructuredRunner(unittest.TextTestRunner):
    """TextTestRunner wired to StructuredResult without resultclass typeshed mismatch."""

    def _makeResult(self) -> StructuredResult:
        return StructuredResult(self.stream, self.descriptions, self.verbosity)


def main() -> int:
    tests_py_dir = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
    suite_dir = os.path.dirname(__file__)
    if tests_py_dir not in sys.path:
        sys.path.insert(0, tests_py_dir)
    suite = unittest.defaultTestLoader.discover(start_dir=suite_dir, top_level_dir=tests_py_dir)
    runner = StructuredRunner(verbosity=2)
    result = runner.run(suite)
    return 0 if result.wasSuccessful() else 1


if __name__ == "__main__":
    sys.exit(main())

"""Unit tests for tests/lint/lint_workflows.py."""

from __future__ import annotations

from pathlib import Path
import sys
import tempfile
import unittest

REPO_ROOT = Path(__file__).resolve().parents[2]
LINT_DIR = REPO_ROOT / "tests" / "lint"
if str(LINT_DIR) not in sys.path:
    sys.path.insert(0, str(LINT_DIR))

import lint_workflows


def _write_minimal_valid_repo(root: Path, *, go_mod_ver: str = "1.27.5") -> None:
    wf_dir = root / ".github" / "workflows"
    wf_dir.mkdir(parents=True, exist_ok=True)
    sha = "a" * 40
    (root / "go.mod").write_text(f"module example.com/test\n\ngo {go_mod_ver}\n", encoding="utf-8")
    (root / "mise.lock").write_text('[[tools.go]]\nversion = "1.27.5"\n', encoding="utf-8")
    (wf_dir / "ci.yml").write_text(
        f"""name: CI
jobs:
  lint:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    steps:
      - uses: actions/checkout@{sha}
      - uses: actions/setup-go@{sha}
        with:
          go-version: '1.27.5'
      - env:
          STRICT_LINT: "1"
        run: |
          make format-check
          make tidy-check
          make lint
  unit-tests:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    steps:
      - env:
          STRICT_TESTS: "1"
          IDE_TEST_RACE: "1"
        run: make test
  ci-gatekeeper:
    runs-on: ubuntu-latest
    timeout-minutes: 5
    needs:
      - lint
      - unit-tests
    steps:
      - run: |
          if [[ "${{{{ needs.lint.result != 'success' || needs.unit-tests.result != 'success' }}}}" == "true" ]]; then
            exit 1
          fi
""",
        encoding="utf-8",
    )
    (wf_dir / "security.yml").write_text(
        f"""name: Security
jobs:
  secret-scan:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    steps:
      - uses: actions/checkout@{sha}
      - run: echo "abc  gl.tar.gz" | sha256sum -c -
  govulncheck:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    steps:
      - uses: golang/govulncheck-action@{sha}
        with:
          go-version-input: '1.27.5'
  codeql:
    runs-on: ubuntu-latest
    timeout-minutes: 20
    strategy:
      matrix:
        language: [go, python, actions]
    steps:
      - uses: github/codeql-action/init@{sha}
      - uses: github/codeql-action/analyze@{sha}
""",
        encoding="utf-8",
    )
    (wf_dir / "macos.yml").write_text(
        f"""name: macOS CI
jobs:
  macos-setup:
    runs-on: macos-15
    timeout-minutes: 25
    steps:
      - uses: actions/checkout@{sha}
      - uses: actions/setup-go@{sha}
        with:
          go-version: '1.27.5'
      - env:
          STRICT_TESTS: "1"
        run: ./tests/run.sh env
""",
        encoding="utf-8",
    )
    (root / ".github" / "dependabot.yml").write_text(
        """version: 2
updates:
  - package-ecosystem: "github-actions"
    directory: "/"
    schedule:
      interval: "weekly"
    groups:
      actions:
        patterns:
          - "*"
""",
        encoding="utf-8",
    )


class TestLintWorkflows(unittest.TestCase):
    def test_repo_workflows_pass(self) -> None:
        self.assertEqual(lint_workflows.lint_workflows(str(REPO_ROOT)), [])

    def test_catches_unpinned_action_and_missing_timeout(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            _write_minimal_valid_repo(root)
            ci_path = root / ".github" / "workflows" / "ci.yml"
            txt = ci_path.read_text(encoding="utf-8")
            txt = txt.replace("a" * 40, "v4", 1).replace("    timeout-minutes: 10\n", "", 1)
            ci_path.write_text(txt, encoding="utf-8")
            errs = "\n".join(lint_workflows.lint_workflows(str(root)))
            self.assertIn("not pinned to a 40-char SHA", errs)
            self.assertIn("missing timeout-minutes", errs)

    def test_catches_gatekeeper_and_gitleaks_gaps(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            _write_minimal_valid_repo(root)
            ci_path = root / ".github" / "workflows" / "ci.yml"
            sec_path = root / ".github" / "workflows" / "security.yml"
            ci_path.write_text(
                ci_path.read_text(encoding="utf-8").replace(
                    "needs.lint.result != 'success' || needs.unit-tests.result != 'success'",
                    "contains(needs.*.result, 'failure')",
                ),
                encoding="utf-8",
            )
            sec_path.write_text(
                sec_path.read_text(encoding="utf-8").replace("sha256sum -c", "cat"),
                encoding="utf-8",
            )
            errs = "\n".join(lint_workflows.lint_workflows(str(root)))
            self.assertIn("needs.*.result", errs)
            self.assertIn("sha256sum -c", errs)

    def test_catches_go_version_drift(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            _write_minimal_valid_repo(root, go_mod_ver="1.22")
            errs = "\n".join(lint_workflows.lint_workflows(str(root)))
            self.assertIn("Go version mismatch", errs)
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            _write_minimal_valid_repo(root)
            mac_path = root / ".github" / "workflows" / "macos.yml"
            mac_path.write_text(
                mac_path.read_text(encoding="utf-8").replace("1.27.5", "1.27.2"),
                encoding="utf-8",
            )
            errs = "\n".join(lint_workflows.lint_workflows(str(root)))
            self.assertIn("Go version mismatch", errs)
            self.assertIn("macos.yml", errs)

    def test_catches_split_codeql_action_shas_and_ungrouped_dependabot(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            _write_minimal_valid_repo(root)
            sec_path = root / ".github" / "workflows" / "security.yml"
            sec_txt = sec_path.read_text(encoding="utf-8")
            sec_path.write_text(
                sec_txt.replace(
                    f"github/codeql-action/analyze@{'a' * 40}",
                    f"github/codeql-action/analyze@{'b' * 40}",
                ),
                encoding="utf-8",
            )
            dep_path = root / ".github" / "dependabot.yml"
            dep_path.write_text(
                'version: 2\nupdates:\n  - package-ecosystem: "github-actions"\n    directory: "/"\n',
                encoding="utf-8",
            )
            errs = "\n".join(lint_workflows.lint_workflows(str(root)))
            self.assertIn("github/codeql-action/* sub-actions must share one commit SHA", errs)
            self.assertIn("missing 'groups:' entry", errs)

    def test_catches_jj_version_drift_and_missing_strict_skip_key(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            _write_minimal_valid_repo(root)
            lock_path = root / "mise.lock"
            lock_path.write_text(
                lock_path.read_text(encoding="utf-8") + '\n[[tools.jj]]\nversion = "0.48.0"\n',
                encoding="utf-8",
            )
            tests_dir = root / "tests"
            tests_dir.mkdir()
            (tests_dir / "test-env.sh").write_text(
                '    skip "Bash jj prompt" "jj not installed" "jj"\n',
                encoding="utf-8",
            )
            errs = "\n".join(lint_workflows.lint_workflows(str(root)))
            self.assertIn("unit-tests jj version", errs)
            self.assertIn("neither installs nor allows skip key 'jj'", errs)


if __name__ == "__main__":
    unittest.main()

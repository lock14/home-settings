"""Unit tests for libexec/ai_hooks_lib reconcilers and TOML helpers."""

from __future__ import annotations

import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock

REPO_ROOT = Path(__file__).resolve().parents[2]
LIBEXEC_DIR = REPO_ROOT / "libexec"
if str(LIBEXEC_DIR) not in sys.path:
    sys.path.insert(0, str(LIBEXEC_DIR))

from ai_hooks_lib.reconcile import (
    ReconcileConfig,
    reconcile_agy,
    reconcile_agy_keybindings,
    reconcile_all,
    reconcile_claude,
    reconcile_claude_keybindings,
    reconcile_codex,
)
from ai_hooks_lib.toml_edit import (
    extract_toml_lhs_key,
    is_managed_codex_notify_span,
    scan_toml_top_level,
    strip_toml_comment_from_line,
)


class TestAiHooksTomlEdit(unittest.TestCase):
    def test_multiline_strings_and_table_detection(self) -> None:
        lines = [
            'prompt = """',
            "[not_a_table]",
            'notify = ["custom"] # not comment',
            '"""',
            'notify = ["ide", "--agent-state", "done"] # legacy',
            "[features]",
            'notify = ["ignored_in_table"]',
        ]
        first_table, stmts = scan_toml_top_level(lines)
        self.assertEqual(first_table, 5)
        self.assertEqual([k for (_, _, k) in stmts], ["prompt", "notify"])
        self.assertTrue(is_managed_codex_notify_span(lines, 4, 4, None))
        cleaned, in_ml = strip_toml_comment_from_line('x = "a#b" # tail', None)
        self.assertEqual(cleaned.strip(), 'x = "a#b"')
        self.assertIsNone(in_ml)
        self.assertEqual(extract_toml_lhs_key('notify = ["ide"]'), "notify")


class TestAiHooksReconcile(unittest.TestCase):
    def _env(self, tmp: str) -> dict[str, str]:
        return {**os.environ, "XDG_CACHE_HOME": os.path.join(tmp, "cache")}

    def test_install_idempotent_and_uninstall_prunes(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            home = os.path.join(tmp, "home")
            os.makedirs(home, exist_ok=True)
            cfg = ReconcileConfig(home_dir=home, mode="install", dry_run=False)
            with mock.patch.dict(os.environ, self._env(tmp), clear=False):
                reconcile_all(cfg)
                self.assertTrue(os.path.isfile(cfg.agy_hooks_path))
                self.assertTrue(os.path.isfile(cfg.claude_settings_path))
                self.assertTrue(os.path.isfile(cfg.codex_config_path))
                self.assertTrue(os.path.isfile(cfg.agy_keybindings_path))
                self.assertTrue(os.path.isfile(cfg.claude_keybindings_path))

                # Second install is idempotent and does not create .bak files
                reconcile_all(cfg)
                self.assertFalse(os.path.exists(cfg.agy_hooks_path + ".bak"))
                self.assertFalse(os.path.exists(cfg.claude_settings_path + ".bak"))
                self.assertFalse(os.path.exists(cfg.codex_config_path + ".bak"))

                un_cfg = ReconcileConfig(home_dir=home, mode="uninstall", dry_run=False)
                reconcile_all(un_cfg)
                self.assertFalse(os.path.exists(cfg.agy_hooks_path))
                self.assertFalse(os.path.exists(cfg.claude_settings_path))
                self.assertFalse(os.path.exists(cfg.codex_config_path))
                self.assertFalse(os.path.exists(cfg.agy_keybindings_path))
                self.assertFalse(os.path.exists(cfg.claude_keybindings_path))

    def test_preserves_custom_entries_and_skips_malformed(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            home = os.path.join(tmp, "home")
            claude_dir = os.path.join(home, ".claude")
            codex_dir = os.path.join(home, ".codex")
            os.makedirs(claude_dir, exist_ok=True)
            os.makedirs(codex_dir, exist_ok=True)

            claude_path = os.path.join(claude_dir, "settings.json")
            with open(claude_path, "w", encoding="utf-8") as fh:
                json.dump(
                    {
                        "hooks": {
                            "Stop": [
                                {"hooks": [{"type": "command", "command": "echo user-hook"}]}
                            ]
                        }
                    },
                    fh,
                )

            codex_path = os.path.join(codex_dir, "config.toml")
            with open(codex_path, "w", encoding="utf-8") as fh:
                fh.write('notify = ["custom-notifier", "arg"]\n')

            cfg = ReconcileConfig(home_dir=home, mode="install", dry_run=False)
            with mock.patch.dict(os.environ, self._env(tmp), clear=False):
                reconcile_claude(cfg)
                reconcile_codex(cfg)
                reconcile_claude_keybindings(cfg)
                reconcile_agy(ReconcileConfig(home_dir=home, mode="install", dry_run=True))
                reconcile_agy_keybindings(ReconcileConfig(home_dir=home, mode="install", dry_run=True))

                self.assertFalse(os.path.exists(cfg.agy_hooks_path))
                self.assertFalse(os.path.exists(cfg.agy_keybindings_path))

                with open(claude_path, encoding="utf-8") as fh:
                    cdata = json.load(fh)
                stop_cmds = [
                    h["command"]
                    for grp in cdata["hooks"]["Stop"]
                    for h in grp["hooks"]
                ]
                self.assertIn("echo user-hook", stop_cmds)
                self.assertTrue(any("ide state done" in c for c in stop_cmds))

                with open(codex_path, encoding="utf-8") as fh:
                    self.assertEqual(fh.read(), 'notify = ["custom-notifier", "arg"]\n')

                # Uninstall removes only managed entries
                un_cfg = ReconcileConfig(home_dir=home, mode="uninstall", dry_run=False)
                reconcile_claude(un_cfg)
                reconcile_codex(un_cfg)
                with open(claude_path, encoding="utf-8") as fh:
                    cdata2 = json.load(fh)
                self.assertEqual(
                    cdata2["hooks"]["Stop"],
                    [{"hooks": [{"type": "command", "command": "echo user-hook"}]}],
                )
                with open(codex_path, encoding="utf-8") as fh:
                    self.assertEqual(fh.read(), 'notify = ["custom-notifier", "arg"]\n')

                # Malformed JSON is skipped safely
                os.makedirs(os.path.dirname(cfg.agy_hooks_path), exist_ok=True)
                with open(cfg.agy_hooks_path, "w", encoding="utf-8") as fh:
                    fh.write("{not valid json")
                reconcile_agy(cfg)
                with open(cfg.agy_hooks_path, encoding="utf-8") as fh:
                    self.assertEqual(fh.read(), "{not valid json")


if __name__ == "__main__":
    unittest.main()

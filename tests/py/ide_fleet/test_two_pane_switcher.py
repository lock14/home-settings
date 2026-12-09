"""Integration tests for 2-pane ai-sw-* switcher, responsive TUI tiers, ide new/agent, and reload."""

from __future__ import annotations

import fcntl
import glob
import json
import os
import pty
import re
import select
import shlex
import shutil
import signal
import struct
import subprocess
import sys
import termios
import threading
import time
import unicodedata
import unittest

from ide_fleet.harness import (
    FleetSandbox,
    IDE_BIN_BUILT,
    IDE_SRC,
    REPO_ROOT,
    TMUX_CONF_SRC,
    drain_pty,
    read_text,
    require_tmux,
    set_ctty,
    wait_until,
)

SGR_STRIP_RE = re.compile(r"\x1b\[[0-9;]*m")


def _require_fzf() -> str:
    fzf_path = shutil.which("fzf")
    if not fzf_path:
        raise unittest.SkipTest("fzf not installed")
    return fzf_path


def _vw_chk(text: str) -> int:
    clean = SGR_STRIP_RE.sub("", text)
    w = 0
    for ch in clean:
        if unicodedata.combining(ch) or ch in ("\ufe0f", "\ufe0e", "\u200d"):
            continue
        w += 2 if unicodedata.east_asian_width(ch) in ("W", "F") else 1
    return w


def _strip_tags(text: str) -> str:
    return re.sub(r"#\[[^\]]*\]", "", text)


class TestTwoPaneSwitcher(unittest.TestCase):
    """Section 12a-12m: live 2-pane ai-sw-* switcher, docking, contention, scroll, and mono-tui."""

    sb: FleetSandbox
    real_fzf_bin: str
    ws_alpha: dict[str, str]
    ws_beta: dict[str, str]
    ws_gamma: dict[str, str]
    ws_int_alpha: dict[str, str]
    ws_int_beta: dict[str, str]
    orig_alpha_w: int
    client_proc: subprocess.Popen[bytes]
    client_mfd: int
    client_name: str
    ai_repl_py: str
    alpha_log: str
    beta_log: str
    browser_log: str
    mock_browser: str
    sw_env: dict[str, str]
    _pump_stop: threading.Event
    _pump_thr: threading.Thread

    @classmethod
    def setUpClass(cls) -> None:
        require_tmux()
        cls.real_fzf_bin = _require_fzf()
        cls.sb = FleetSandbox()
        cls.ws_alpha, cls.ws_beta, cls.ws_gamma, _ = cls.sb.setup_three_workspaces(bump_beta=False)
        cls.client_proc, cls.client_mfd, cls.client_name = cls.sb.attach_pty("alpha-ws")

        cls.sb.tmux("set-environment", "-gu", "IDE_FZF_BIN", check=False)
        cls.sb.tmux("set-environment", "-gu", "MOCK_FZF_KEY", check=False)
        cls.sb.tmux("set-environment", "-gu", "MOCK_FZF_TARGET", check=False)

        cls.browser_log = os.path.join(cls.sb.root, "browser_sw_pr.log")
        cls.mock_browser = os.path.join(cls.sb.root, "mock-sw-browser.sh")
        with open(cls.mock_browser, "w", encoding="utf-8") as bf:
            bf.write(f'#!/bin/sh\nprintf "%s\\n" "$1" >> {shlex.quote(cls.browser_log)}\n')
        os.chmod(cls.mock_browser, 0o755)

        cls.ai_repl_py = os.path.join(cls.sb.root, "mock_ai_repl.py")
        with open(cls.ai_repl_py, "w", encoding="utf-8") as repl_fh:
            repl_fh.write(
                "#!/usr/bin/env python3\n"
                "import sys\n"
                "tag = sys.argv[1]\n"
                "log_p = sys.argv[2]\n"
                "print(f'LIVE_AGENT_READY:{tag}', flush=True)\n"
                "for raw in sys.stdin:\n"
                "    s = raw.strip()\n"
                "    with open(log_p, 'a', encoding='utf-8') as lf:\n"
                "        lf.write(s + '\\n')\n"
                "    print(f'AGENT_ACK:{tag}:{s}', flush=True)\n"
            )
        os.chmod(cls.ai_repl_py, 0o755)

        cls.alpha_log = os.path.join(cls.sb.root, "int_alpha_in.log")
        cls.beta_log = os.path.join(cls.sb.root, "int_beta_in.log")
        cls.ws_int_alpha = cls.sb.make_ws(
            "int-alpha",
            ai_cmd=f"python3 -B {shlex.quote(cls.ai_repl_py)} alpha {shlex.quote(cls.alpha_log)}",
            ed_cmd="printf 'INT_ALPHA_ED\\n'; sleep 300",
            ai_cli="claude",
            git_branch="feat/live-ai",
        )
        cls.ws_int_beta = cls.sb.make_ws(
            "int-beta",
            ai_cmd=f"python3 -B {shlex.quote(cls.ai_repl_py)} beta {shlex.quote(cls.beta_log)}",
            ed_cmd="printf 'INT_BETA_ED\\n'; sleep 300",
            ai_cli="codex",
            git_branch="main",
        )
        ready = wait_until(
            lambda: "LIVE_AGENT_READY:alpha" in cls.sb.tmux_out("capture-pane", "-p", "-t", cls.ws_int_alpha["ai"])
            and "LIVE_AGENT_READY:beta" in cls.sb.tmux_out("capture-pane", "-p", "-t", cls.ws_int_beta["ai"]),
            timeout=5.0,
        )
        if not ready:
            raise AssertionError("mock live AI REPLs did not become ready")

        cls.sb.tmux("resize-pane", "-t", cls.ws_int_alpha["ai"], "-x", "94", check=True)
        cls.orig_alpha_w = int(cls.sb.tmux_out("display-message", "-p", "-t", cls.ws_int_alpha["ai"], "#{pane_width}") or "0")
        assert cls.orig_alpha_w >= 90

        cls.sb.run_cmd(
            [cls.sb.ide_bin, "state", "done", "--message", "Ready for interactive follow-up", "int-alpha"],
            env=cls.sb.sess_env("int-alpha", cls.ws_int_alpha["ed"]),
            check=True,
        )
        cls.sb.run_cmd([cls.sb.ide_bin, "_internal", "park", "ai", "int-beta"], env=cls.sb.sess_env("int-beta", cls.ws_int_beta["ed"]), check=True)
        cls.sb.run_cmd([cls.sb.ide_bin, "state", "running", "int-beta"], env=cls.sb.sess_env("int-beta", cls.ws_int_beta["ai"]), check=True)

        cls.sb.tmux("switch-client", "-c", cls.client_name, "-t", "=int-alpha", check=True)
        cls.sb.tmux("select-pane", "-t", cls.ws_int_alpha["ed"], check=True)
        drain_pty(cls.client_mfd)
        os.write(cls.client_mfd, b"\x1b[I")
        time.sleep(0.05)
        drain_pty(cls.client_mfd)

        cls._pump_stop = threading.Event()

        def _pty_pump_fn() -> None:
            while not cls._pump_stop.is_set():
                try:
                    r_fds, _, _ = select.select([cls.client_mfd], [], [], 0.02)
                    if r_fds:
                        os.read(cls.client_mfd, 16384)
                except OSError:
                    break

        cls._pump_thr = threading.Thread(target=_pty_pump_fn, daemon=True)
        cls._pump_thr.start()
        cls.sw_env = {
            **cls.sb.sess_env("int-alpha", cls.ws_int_alpha["ed"]),
            "IDE_CLIENT": cls.client_name,
            "IDE_FZF_BIN": cls.real_fzf_bin,
            "IDE_PREVIEW_INTERVAL": "0.06",
        }

    @classmethod
    def tearDownClass(cls) -> None:
        if hasattr(cls, "_pump_stop"):
            cls._pump_stop.set()
        if hasattr(cls, "_pump_thr"):
            cls._pump_thr.join(timeout=2.0)
        if hasattr(cls, "sb"):
            cls.sb.cleanup()

    def _active_sw_sess(self) -> str:
        for ln in self.sb.tmux_out("list-sessions", "-F", "#{session_name}").splitlines():
            s = ln.strip()
            if s.startswith("ai-sw-"):
                return s
        return ""

    def _sw_ready(self) -> str:
        s = self._active_sw_sess()
        if not s:
            return ""
        if self.sb.tmux_out("show-options", "-qv", "-t", f"={s}:", "@ide_sw_done").strip() == "1":
            return ""
        att = self.sb.tmux_out("display-message", "-p", "-t", f"={s}:", "#{session_attached}").strip()
        fp = self.sb.tmux_out("show-options", "-qv", "-t", f"={s}:", "@ide_sw_fzf_pane").strip()
        if att not in ("", "0") and fp:
            cap = self.sb.tmux_out("capture-pane", "-p", "-t", fp)
            if "IDE >" in cap and "0/0" not in cap and any(st in cap for st in ("IDLE", "WORKING", "DONE", "APPROVAL", "QUOTA", "SHELL")):
                return s
        return ""

    def _close_sw(self, sw_proc: subprocess.Popen[bytes] | None) -> None:
        if sw_proc is not None and sw_proc.poll() is None:
            try:
                os.write(self.client_mfd, b"\x1bw")
                sw_proc.wait(timeout=3.0)
            except Exception:
                sw_proc.kill()
                sw_proc.wait(timeout=2.0)

    def test_01_lazy_docking_parked_ai_and_zoom_restore(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        sw_proc: subprocess.Popen[bytes] | None = None
        try:
            # 12a-12d: open 2-pane switcher, lazy browse, Alt+l dock + send + Alt+h undock, parked int-beta, Alt+u copy-mode, Alt+w close
            sw_proc = subprocess.Popen(
                [ide_bin, "switch", "int-alpha"],
                stdin=subprocess.DEVNULL,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                env=self.sw_env,
            )
            sw_sess = wait_until(
                lambda: (
                    s
                    if (s := self._sw_ready())
                    and self.sb.tmux_out("show-options", "-qv", "-t", f"={s}:", "@ide_sw_selected_sess").strip() == "int-alpha"
                    and (sp0 := self.sb.tmux_out("show-options", "-qv", "-t", f"={s}:", "@ide_sw_slot_pane").strip())
                    and "LIVE_AGENT_READY:alpha" in self.sb.tmux_out("capture-pane", "-p", "-t", sp0)
                    else ""
                ),
                timeout=6.0,
            )
            self.assertTrue(sw_sess)
            fzf_p = self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess}:", "@ide_sw_fzf_pane").strip()
            slot_p = self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess}:", "@ide_sw_slot_pane").strip()
            self.assertEqual(self.sb.tmux_out("list-panes", "-t", f"={sw_sess}:", "-F", "#{pane_id}").splitlines(), [fzf_p, slot_p])

            home_ai_sess, home_ai_w_s = (
                self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}\t#{pane_width}").split("\t") + ["", ""]
            )[:2]
            self.assertEqual(home_ai_sess, "int-alpha")
            self.assertEqual(int(home_ai_w_s or "0"), self.orig_alpha_w)

            self.assertTrue(
                wait_until(
                    lambda: "Ready for interactive follow-up" in (fcap := self.sb.tmux_out("capture-pane", "-p", "-t", fzf_p))
                    and "LIVE_AGENT_READY:alpha" not in fcap,
                    timeout=4.0,
                )
            )
            list_while_open = self.sb.run_cmd([ide_bin, "list"], env=down_env, check=True).stdout
            self.assertNotIn(sw_sess, list_while_open)
            alpha_row_open = next((ln for ln in list_while_open.splitlines() if "int-alpha" in ln), "")
            self.assertIn("DONE", alpha_row_open)
            self.assertNotIn("SHELL", alpha_row_open)

            # 12b: Alt+l lazily docks & focuses right AI pane and auto-acks
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess}:", "#{pane_id}") == self.ws_int_alpha["ai"]
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}") == sw_sess
                    and self.sb.tmux_out("show-options", "-qv", "-t", "=int-alpha:", "@ide_ai_state") == "idle"
                    and self.sb.tmux_out("show-options", "-qv", "-t", "=int-alpha:", "@ide_ai_attn") == "0",
                    timeout=4.0,
                )
            )
            ph_sess, ph_w_s = (
                self.sb.tmux_out("display-message", "-p", "-t", slot_p, "#{session_name}\t#{pane_width}").split("\t") + ["", ""]
            )[:2]
            self.assertEqual(ph_sess, "int-alpha")
            self.assertEqual(int(ph_w_s or "0"), self.orig_alpha_w)
            list_while_docked = self.sb.run_cmd([ide_bin, "list"], env=down_env, check=True).stdout
            self.assertNotIn(sw_sess, list_while_docked)
            alpha_row_docked = next((ln for ln in list_while_docked.splitlines() if "int-alpha" in ln), "")
            self.assertIn("IDLE", alpha_row_docked)
            self.assertNotIn("SHELL", alpha_row_docked)

            os.write(self.client_mfd, b"HELLO_EMBEDDED_AI_1\r")
            self.assertTrue(
                wait_until(
                    lambda: "AGENT_ACK:alpha:HELLO_EMBEDDED_AI_1" in self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_int_alpha["ai"])
                    and os.path.isfile(self.alpha_log)
                    and "HELLO_EMBEDDED_AI_1" in read_text(self.alpha_log),
                    timeout=4.0,
                )
            )
            self.sb.run_cmd(
                [ide_bin, "send", "--stdin", sw_sess],
                env=self.sb.sess_env("int-alpha", self.ws_int_alpha["ai"]),
                input_text="SENT_IN_SWITCHER\n",
                check=True,
            )
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}"), sw_sess)
            self.assertTrue(wait_until(lambda: "AGENT_ACK:alpha:SENT_IN_SWITCHER" in self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_int_alpha["ai"]), timeout=4.0))

            os.write(self.client_mfd, b"\x1bh")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess}:", "#{pane_id}") == fzf_p
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}") == "int-alpha"
                    and "IDLE" in self.sb.tmux_out("capture-pane", "-p", "-t", fzf_p)
                    and "AGENT_ACK:alpha:SENT_IN_SWITCHER" in self.sb.tmux_out("capture-pane", "-p", "-t", slot_p),
                    timeout=4.0,
                )
            )
            self.assertEqual(int(self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{pane_width}") or "0"), self.orig_alpha_w)

            # 12c: parked int-beta
            os.write(self.client_mfd, b"int-beta")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess}:", "@ide_sw_selected_sess").strip() == "int-beta"
                    and "LIVE_AGENT_READY:beta" in self.sb.tmux_out("capture-pane", "-p", "-t", slot_p)
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_beta["ai"], "#{session_name}") == "int-beta",
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"\x1ba")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess}:", "#{pane_id}") == self.ws_int_beta["ai"]
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_beta["ai"], "#{session_name}") == sw_sess,
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"BETA_LIVE_TURN\r")
            self.assertTrue(wait_until(lambda: "AGENT_ACK:beta:BETA_LIVE_TURN" in self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_int_beta["ai"]), timeout=4.0))
            os.write(self.client_mfd, b"\x1ba")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess}:", "#{pane_id}") == fzf_p
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_beta["ai"], "#{session_name}") == "int-beta"
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_beta["ai"], "#{window_name}").startswith("_ide_park_"),
                    timeout=4.0,
                )
            )
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=int-beta:", "@ide_ai_parked"), "1")

            os.write(self.client_mfd, b"\x15int-alpha")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess}:", "@ide_sw_selected_sess").strip() == "int-alpha"
                    and "LIVE_AGENT_READY:alpha" in self.sb.tmux_out("capture-pane", "-p", "-t", slot_p),
                    timeout=4.0,
                )
            )

            # 12d: copy-mode in docked AI and Alt+w close
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess}:", "#{pane_id}") == self.ws_int_alpha["ai"], timeout=4.0))
            os.write(self.client_mfd, b"\x1bu")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{pane_in_mode}") == "1", timeout=3.0))
            os.write(self.client_mfd, b"\x1b")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{pane_in_mode}") == "0", timeout=3.0))
            os.write(self.client_mfd, b"\x1bw")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertEqual(self._active_sw_sess(), "")
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}"), "int-alpha")
            self.assertEqual(int(self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{pane_width}") or "0"), self.orig_alpha_w)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "int-alpha")

            # Zoomed Editor preservation + duplicate ide switch toggle
            self.sb.tmux("select-pane", "-t", self.ws_int_alpha["ed"], check=True)
            self.sb.tmux("resize-pane", "-Z", "-t", self.ws_int_alpha["ed"], check=True)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ed"], "#{window_zoomed_flag}"), "1")
            sw_proc = subprocess.Popen(
                [ide_bin, "switch", "int-alpha"],
                stdin=subprocess.DEVNULL,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                env=self.sw_env,
            )
            sw_sess_z = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_z)
            os.write(self.client_mfd, b"int-alpha")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_z}:", "@ide_sw_selected_sess").strip() == "int-alpha", timeout=4.0))
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ed"], "#{window_zoomed_flag}"), "1")
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}") == sw_sess_z, timeout=4.0))
            self.sb.run_cmd([ide_bin, "switch", "int-alpha"], env=self.sw_env, check=True)
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertEqual(self._active_sw_sess(), "")
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ed"], "#{window_zoomed_flag}"), "1")
            self.sb.tmux("resize-pane", "-Z", "-t", self.ws_int_alpha["ed"], check=True)
        finally:
            self._close_sw(sw_proc)

    def test_02_jump_out_subcase_b_and_adversarial_binds(self) -> None:
        ide_bin = self.sb.ide_bin
        sw_proc: subprocess.Popen[bytes] | None = None
        int_alpha_nvim_sock = ""
        try:
            # 12e: Alt+e jump-out and Ctrl+Click open-link jump-out
            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_e = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_e)
            os.write(self.client_mfd, b"int-beta")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_e}:", "@ide_sw_selected_sess").strip() == "int-beta", timeout=4.0))
            os.write(self.client_mfd, b"\x1be")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "int-beta"
                    and self.sb.tmux_out("display-message", "-p", "-t", "=int-beta:", "#{@ide_role}") == "editor",
                    timeout=4.0,
                )
            )

            if shutil.which("nvim"):
                click_target_py = os.path.join(self.ws_int_alpha["dir"], "clicked_mod.py")
                with open(click_target_py, "w", encoding="utf-8") as cfh:
                    cfh.write("line1 = 1\nline2 = 2\nline3 = 3\nline4 = 4\nline5 = 5\n")
                int_alpha_nvim_sock = os.path.join(self.sb.xdg_run, "nvim-ide-int-alpha.sock")
                self.sb.tmux("respawn-pane", "-k", "-t", self.ws_int_alpha["ed"], "-c", self.ws_int_alpha["dir"], f"nvim --clean --listen {shlex.quote(int_alpha_nvim_sock)}", check=True)
                self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(int_alpha_nvim_sock, "1+1", "2"), timeout=5.0))
                sw_env_beta = {**self.sb.sess_env("int-beta", self.ws_int_beta["ed"]), "IDE_CLIENT": self.client_name, "IDE_FZF_BIN": self.real_fzf_bin, "IDE_PREVIEW_INTERVAL": "0.06"}
                sw_proc = subprocess.Popen([ide_bin, "switch", "int-beta"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=sw_env_beta)
                sw_sess_lk = wait_until(self._sw_ready, timeout=6.0)
                self.assertTrue(sw_sess_lk)
                os.write(self.client_mfd, b"int-alpha")
                self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_lk}:", "@ide_sw_selected_sess").strip() == "int-alpha", timeout=4.0))
                self.sb.run_cmd([ide_bin, "_internal", "open-link", "", "clicked_mod.py:4", self.ws_int_beta["dir"], sw_sess_lk], env=self.sb.sess_env("int-beta", self.ws_int_beta["ed"]), check=True)
                assert sw_proc is not None
                self.assertEqual(sw_proc.wait(timeout=6.0), 0)
                sw_proc = None
                self.assertTrue(
                    wait_until(
                        lambda: self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "int-alpha"
                        and self.sb.tmux_out("display-message", "-p", "-t", "=int-alpha:", "#{@ide_role}") == "editor"
                        and self.sb.nvim_expr_eq(int_alpha_nvim_sock, "fnamemodify(bufname('%'), ':t') . ':' . line('.')", "clicked_mod.py:4"),
                        timeout=4.0,
                    )
                )

            # 12f: Docked AI pane exit recovery (Subcase B) & Ctrl+x inside switcher
            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_x = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_x)
            os.write(self.client_mfd, b"int-beta")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_x}:", "@ide_sw_selected_sess").strip() == "int-beta", timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_beta["ai"], "#{session_name}") == sw_sess_x
                    and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_x}:", "#{pane_id}") == self.ws_int_beta["ai"],
                    timeout=4.0,
                )
            )
            self.sb.tmux("kill-pane", "-t", self.ws_int_beta["ai"], check=True)
            self.assertTrue(wait_until(lambda: len(self.sb.tmux_out("list-panes", "-t", f"={sw_sess_x}:", "-F", "#{pane_id}").splitlines()) == 2, timeout=4.0))
            os.write(self.client_mfd, b"\x15int-alpha")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_x}:", "@ide_sw_selected_sess").strip() == "int-alpha"
                    and (sp_x := self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_x}:", "@ide_sw_slot_pane").strip())
                    and "LIVE_AGENT_READY:alpha" in self.sb.tmux_out("capture-pane", "-p", "-t", sp_x),
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"\x15int-beta")
            time.sleep(0.15)
            os.write(self.client_mfd, b"\x18")
            self.assertTrue(wait_until(lambda: self.sb.tmux("has-session", "-t", "=int-beta", check=False).returncode != 0, timeout=4.0))
            os.write(self.client_mfd, b"\x1bw")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None

            # 12g: Adversarial regressions
            self.sb.tmux("send-keys", "-t", self.ws_int_alpha["ai"], "WRAP_URL_TEST https://example.com/switcher-wrapped-path/seg-one-\nseg-two-leaf\n")
            self.assertTrue(wait_until(lambda: "seg-two-leaf" in self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_int_alpha["ai"]), timeout=4.0))
            open(self.browser_log, "w", encoding="utf-8").close()
            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_adv = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_adv)
            fzf_adv = self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_fzf_pane").strip()
            os.write(self.client_mfd, b"int-alpha")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_selected_sess").strip() == "int-alpha", timeout=4.0))

            self.sb.run_cmd(
                [ide_bin, "_internal", "open-link", "", "seg-two-leaf", self.ws_int_alpha["dir"], sw_sess_adv],
                env={**self.sb.sess_env("int-alpha", self.ws_int_alpha["ai"]), "IDE_BROWSER": self.mock_browser},
                check=True,
            )
            self.assertTrue(
                wait_until(
                    lambda: os.path.isfile(self.browser_log) and "https://example.com/switcher-wrapped-path/seg-one-seg-two-leaf" in read_text(self.browser_log),
                    timeout=4.0,
                )
            )

            os.write(self.client_mfd, b"\x1bh")
            time.sleep(0.15)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{pane_id}"), fzf_adv)
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{pane_id}") == self.ws_int_alpha["ai"], timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            time.sleep(0.15)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{pane_id}"), self.ws_int_alpha["ai"])
            os.write(self.client_mfd, b"\x1bz")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{window_zoomed_flag}") == "1", timeout=4.0))
            os.write(self.client_mfd, b"\x1ba")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{pane_id}") == fzf_adv
                    and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{window_zoomed_flag}") == "0"
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}") == "int-alpha",
                    timeout=4.0,
                )
            )

            os.write(self.client_mfd, b"\x1bn")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_mode") == "new"
                    and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{window_zoomed_flag}") == "1"
                    and "New IDE >" in self.sb.tmux_out("capture-pane", "-p", "-t", fzf_adv),
                    timeout=4.0,
                )
            )
            for nav_seq in (b"\x1ba", b"\x1bl", b"\x1bh"):
                os.write(self.client_mfd, nav_seq)
                time.sleep(0.1)
                self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{pane_id}"), fzf_adv)
                self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{window_zoomed_flag}"), "1")
            os.write(self.client_mfd, b"\x1b")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_mode") == "sessions"
                    and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{window_zoomed_flag}") == "0"
                    and "IDE >" in (cap_s := self.sb.tmux_out("capture-pane", "-p", "-t", fzf_adv))
                    and "New IDE >" not in cap_s,
                    timeout=4.0,
                )
            )

            time.sleep(0.05)
            os.write(self.client_mfd, b"zzz-no-match")
            self.assertTrue(wait_until(lambda: "zzz-no-match" in self.sb.tmux_out("capture-pane", "-p", "-t", fzf_adv), timeout=4.0))
            os.write(self.client_mfd, b"\x1br")
            self.assertTrue(
                wait_until(
                    lambda: sw_proc is not None
                    and sw_proc.poll() is None
                    and self._active_sw_sess() == sw_sess_adv
                    and "IDE >" in (cap_nm := self.sb.tmux_out("capture-pane", "-p", "-t", fzf_adv))
                    and "zzz-no-match" not in cap_nm,
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"gamma-ws")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_selected_sess").strip() == "gamma-ws", timeout=4.0))
            os.write(self.client_mfd, b"\x1br")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_mode") == "new"
                    and self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_new_title") == "AI Agent · gamma-ws"
                    and self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_hint") == "(Esc: back)"
                    and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{window_zoomed_flag}") == "1"
                    and "1. Restart agy" in self.sb.tmux_out("capture-pane", "-p", "-t", fzf_adv),
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"\x1b")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_mode") == "sessions"
                    and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_adv}:", "#{window_zoomed_flag}") == "0"
                    and "IDE >" in (cap_ag := self.sb.tmux_out("capture-pane", "-p", "-t", fzf_adv))
                    and "1. Restart agy" not in cap_ag,
                    timeout=4.0,
                )
            )

            os.write(self.client_mfd, b"int-alpha")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_adv}:", "@ide_sw_selected_sess").strip() == "int-alpha", timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}") == sw_sess_adv, timeout=4.0))

            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
            self.sb.run_cmd([ide_bin, "_internal", "focus", "editor"], env=self.sb.sess_env("int-alpha", self.ws_int_alpha["ai"]), check=True)
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(
                wait_until(
                    lambda: self._active_sw_sess() == ""
                    and self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "int-alpha"
                    and self.sb.tmux_out("display-message", "-p", "-t", "=int-alpha:", "#{@ide_role}") == "editor",
                    timeout=4.0,
                )
            )

            self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Urgent approval", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True)
            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            self.assertTrue(wait_until(self._sw_ready, timeout=6.0))
            os.write(self.client_mfd, b"\x1bW")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(
                wait_until(
                    lambda: self._active_sw_sess() == ""
                    and self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "gamma-ws"
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_gamma["ai"], "#{session_name}") == "gamma-ws",
                    timeout=4.0,
                )
            )
            self.sb.run_cmd([ide_bin, "state", "idle", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True)
        finally:
            if int_alpha_nvim_sock and os.path.exists(int_alpha_nvim_sock):
                subprocess.run(
                    ["nvim", "--headless", "--server", int_alpha_nvim_sock, "--remote-send", "<C-\\><C-n><Cmd>qall!<CR>"],
                    env=self.sb.base_env,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                    timeout=2,
                    check=False,
                )
            self._close_sw(sw_proc)

    def test_03_outside_tmux_seeded_and_parked_exit_and_scroll_wheel(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        sw_proc: subprocess.Popen[bytes] | None = None
        try:
            # 12h: outside-tmux PTY ide -s attach
            self.sb.tmux("select-pane", "-t", self.ws_int_alpha["ai"], check=True)
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
            self.sb.run_cmd([ide_bin, "state", "done", "--message", "Standalone attach done", "int-alpha"], env=self.sb.sess_env("int-alpha", self.ws_int_alpha["ed"]), check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=int-alpha:", "@ide_ai_attn"), "1")

            ext_mfd, ext_sfd = pty.openpty()
            fcntl.ioctl(ext_sfd, termios.TIOCSWINSZ, struct.pack("HHHH", 40, 140, 0, 0))
            ext_pump_stop = threading.Event()
            ext_proc: subprocess.Popen[bytes] | None = None
            try:
                ext_proc = subprocess.Popen(
                    [ide_bin, "-s"],
                    stdin=ext_sfd,
                    stdout=ext_sfd,
                    stderr=ext_sfd,
                    env={**self.sb.base_env, "TMUX": "", "TMUX_PANE": "", "IDE_FZF_BIN": self.real_fzf_bin, "IDE_PREVIEW_INTERVAL": "0.06"},
                    close_fds=True,
                    preexec_fn=lambda fd=ext_sfd: set_ctty(fd),
                )
                os.close(ext_sfd)
                ext_sfd = -1

                def _ext_pump() -> None:
                    while not ext_pump_stop.is_set():
                        try:
                            rfds, _, _ = select.select([ext_mfd], [], [], 0.02)
                            if rfds:
                                os.read(ext_mfd, 16384)
                        except OSError:
                            break

                threading.Thread(target=_ext_pump, daemon=True).start()
                sw_ext = wait_until(self._sw_ready, timeout=6.0)
                self.assertTrue(sw_ext)
                os.write(ext_mfd, b"int-alpha")
                self.assertTrue(
                    wait_until(
                        lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_ext}:", "@ide_sw_selected_sess").strip() == "int-alpha"
                        and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}") == "int-alpha",
                        timeout=4.0,
                    )
                )
                os.write(ext_mfd, b"\r")
                self.assertTrue(
                    wait_until(
                        lambda: self._active_sw_sess() == "" and self.sb.tmux_out("list-clients", "-t", "=int-alpha", "-F", "#{client_name}") != "",
                        timeout=5.0,
                    )
                )
                self.assertEqual(glob.glob(os.path.join(self.sb.xdg_run, "ide-sw-res-*")), [])
                self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=int-alpha:", "@ide_ai_attn"), "0")
                self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=int-alpha:", "@ide_ai_state"), "idle")
            finally:
                ext_pump_stop.set()
                if ext_sfd >= 0:
                    try:
                        os.close(ext_sfd)
                    except OSError:
                        pass
                try:
                    os.close(ext_mfd)
                except OSError:
                    pass
                if ext_proc is not None and ext_proc.poll() is None:
                    ext_proc.terminate()
                    ext_proc.wait(timeout=2.0)

            # 12i: spaced/quoted ide_self & stale @ide_ai_pane guard
            spaced_dir = os.path.join(self.sb.root, "dir with 'quote' and space", "bin")
            os.makedirs(spaced_dir, exist_ok=True)
            spaced_ide_bin = os.path.join(spaced_dir, "ide")
            shutil.copyfile(IDE_SRC, spaced_ide_bin)
            os.chmod(spaced_ide_bin, 0o755)
            spaced_build_dir = os.path.join(os.path.dirname(spaced_dir), ".build")
            os.makedirs(spaced_build_dir, exist_ok=True)
            shutil.copyfile(IDE_BIN_BUILT, os.path.join(spaced_build_dir, "ide"))
            os.chmod(os.path.join(spaced_build_dir, "ide"), 0o755)

            gamma_ed_pane = self.ws_gamma["ed"]
            self.sb.tmux("set-option", "-q", "-t", "=int-alpha:", "@ide_ai_pane", gamma_ed_pane, check=True)
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
            sw_proc = subprocess.Popen([spaced_ide_bin, "switch", "gamma-ws"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_seed = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_seed)
            fzf_seed = self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_seed}:", "@ide_sw_fzf_pane").strip()
            top_selected = wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_seed}:", "@ide_sw_selected_sess").strip(), timeout=4.0)
            self.assertTrue(top_selected)
            self.assertTrue(wait_until(lambda: "Workspace:" in (c := self.sb.tmux_out("capture-pane", "-p", "-t", fzf_seed)) and "VCS      :" in c, timeout=4.0))
            self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Seeded live update", top_selected], env=self.sw_env, check=True)
            self.assertTrue(wait_until(lambda: "Seeded live update" in self.sb.tmux_out("capture-pane", "-p", "-t", fzf_seed), timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_seed}:", "@ide_sw_visited_ai").strip() == "1", timeout=4.0))
            os.write(self.client_mfd, b"\x1bh")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_seed}:", "#{pane_id}").strip() == fzf_seed, timeout=4.0))
            os.write(self.client_mfd, b"int-alpha")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", "=int-alpha:", "@ide_ai_pane").strip() == self.ws_int_alpha["ai"], timeout=4.0))
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", gamma_ed_pane, "#{session_name}").strip(), "gamma-ws")
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", gamma_ed_pane, "#{@ide_owner_sess}").strip(), "")
            self.sb.run_cmd([ide_bin, "state", "idle", top_selected], env=self.sw_env, check=True)
            os.write(self.client_mfd, b"\x1bw")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(wait_until(lambda: self._active_sw_sess() == "", timeout=4.0))
            self.assertEqual(glob.glob(os.path.join(self.sb.xdg_run, "ide-sw-res-*")), [])

            # 12j: zoomed home AI + directory Ctrl+Click + parked-AI exit
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=int-alpha", check=True)
            self.sb.tmux("select-pane", "-t", self.ws_int_alpha["ai"], check=True)
            self.sb.tmux("resize-pane", "-Z", "-t", self.ws_int_alpha["ai"], check=True)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{window_zoomed_flag}"), "1")
            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_aiz = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_aiz)
            os.write(self.client_mfd, b"int-alpha")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_aiz}:", "@ide_sw_selected_sess").strip() == "int-alpha", timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_aiz}:", "#{pane_id}") == self.ws_int_alpha["ai"]
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}") == sw_sess_aiz,
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"\x1bz")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_aiz}:", "#{window_zoomed_flag}") == "1", timeout=4.0))
            os.write(self.client_mfd, b"\x1bw")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(
                wait_until(
                    lambda: self._active_sw_sess() == ""
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{session_name}") == "int-alpha"
                    and self.sb.tmux_out("display-message", "-p", "-t", self.ws_int_alpha["ai"], "#{window_zoomed_flag}") == "1",
                    timeout=4.0,
                )
            )
            self.sb.tmux("resize-pane", "-Z", "-t", self.ws_int_alpha["ai"], check=True)

            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
            sw_proc = subprocess.Popen([ide_bin, "switch", "gamma-ws"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_dir = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_dir)
            os.write(self.client_mfd, b"int-alpha")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_dir}:", "@ide_sw_selected_sess").strip() == "int-alpha", timeout=4.0))
            self.sb.run_cmd([ide_bin, "_internal", "open-link", "", "sub", self.ws_gamma["dir"], sw_sess_dir], env={**self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), "IDE_CD_SKIP_SHELL": "1"}, check=True)
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(
                wait_until(
                    lambda: self._active_sw_sess() == ""
                    and self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "int-alpha"
                    and self.sb.tmux_out("show-options", "-qv", "-t", "=int-alpha:", "@ide_workdir") == os.path.realpath(os.path.join(self.ws_int_alpha["dir"], "sub")),
                    timeout=4.0,
                )
            )
            self.sb.run_cmd([ide_bin, "cd", "--reset", "int-alpha"], env={**self.sb.sess_env("int-alpha", self.ws_int_alpha["ed"]), "IDE_CD_SKIP_SHELL": "1"}, check=True)

            ws_subb = self.sb.make_ws("subb-ws", ai_cmd="exec sleep 300", ed_cmd="exec sleep 300", ai_cli="claude")
            self.sb.tmux("select-pane", "-t", ws_subb["ed"], check=True)
            self.sb.tmux("resize-pane", "-Z", "-t", ws_subb["ed"], check=True)
            if self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_term_parked") == "1":
                self.sb.run_cmd([ide_bin, "_internal", "park", "term", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
            if self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_parked") != "1":
                self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
            self.sb.run_cmd([ide_bin, "state", "approval", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True)
            self.sb.tmux("select-pane", "-t", self.ws_gamma["ed"], check=True)
            if self.sb.tmux_out("display-message", "-p", "-t", self.ws_gamma["ed"], "#{window_zoomed_flag}") != "1":
                self.sb.tmux("resize-pane", "-Z", "-t", self.ws_gamma["ed"], check=True)

            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_pk = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_pk)
            os.write(self.client_mfd, b"subb-ws")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_pk}:", "@ide_sw_selected_sess").strip() == "subb-ws", timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_subb["ai"], "#{session_name}") == sw_sess_pk and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_pk}:", "#{pane_id}") == ws_subb["ai"], timeout=4.0))
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", ws_subb["ed"], "#{window_zoomed_flag}"), "0")
            self.sb.tmux("kill-pane", "-t", ws_subb["ai"], check=True)
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_subb["ed"], "#{window_zoomed_flag}") == "1", timeout=4.0))
            os.write(self.client_mfd, b"\x15gamma-ws")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_pk}:", "@ide_sw_selected_sess").strip() == "gamma-ws", timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_gamma["ai"], "#{session_name}") == sw_sess_pk and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_pk}:", "#{pane_id}") == self.ws_gamma["ai"], timeout=4.0))
            self.sb.tmux("kill-pane", "-t", self.ws_gamma["ai"], check=True)
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_parked") == "0"
                    and self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_attn") == "0",
                    timeout=4.0,
                )
            )
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.ws_gamma["ed"], "#{window_zoomed_flag}"), "1")
            os.write(self.client_mfd, b"\x1bw")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.sb.run_cmd([ide_bin, "quit", "--force", "subb-ws"], env=down_env, check=False)

            # 12k: Subcase C + concurrent 2-client Alt+l contention
            ws_subc = self.sb.make_ws(
                "subc-ws",
                ai_cmd=f"python3 -B {shlex.quote(self.ai_repl_py)} subc {shlex.quote(os.path.join(self.sb.root, 'subc.log'))}",
                ed_cmd="exec sleep 300",
                ai_cli="claude",
            )
            self.assertTrue(wait_until(lambda: "LIVE_AGENT_READY:subc" in self.sb.tmux_out("capture-pane", "-p", "-t", ws_subc["ai"]), timeout=4.0))
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=subc-ws", check=True)
            sw_proc = subprocess.Popen([ide_bin, "switch", "subc-ws"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_subc = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_subc)
            os.write(self.client_mfd, b"subc-ws")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_subc}:", "@ide_sw_selected_sess").strip() == "subc-ws", timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_subc["ai"], "#{session_name}") == sw_sess_subc and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_subc}:", "#{pane_id}") == ws_subc["ai"], timeout=4.0))
            subc_slot = self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_subc}:", "@ide_sw_slot_pane").strip()
            self.assertTrue(subc_slot)
            self.sb.tmux("kill-pane", "-t", subc_slot, check=True)
            os.write(self.client_mfd, b"\x1bw")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(
                wait_until(
                    lambda: self._active_sw_sess() == ""
                    and self.sb.tmux_out("display-message", "-p", "-t", ws_subc["ai"], "#{session_name}") == "subc-ws"
                    and self.sb.tmux_out("show-options", "-qv", "-t", "=subc-ws:", "@ide_docked_in") == "",
                    timeout=4.0,
                )
            )
            self.sb.tmux("send-keys", "-t", ws_subc["ai"], "STILL_ALIVE_AFTER_SUBC", "C-m", check=True)
            self.assertTrue(wait_until(lambda: "AGENT_ACK:subc:STILL_ALIVE_AFTER_SUBC" in self.sb.tmux_out("capture-pane", "-p", "-t", ws_subc["ai"]), timeout=4.0))

            self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Contested blocker", "subc-ws"], env=self.sb.sess_env("subc-ws", ws_subc["ai"]), check=True)
            _, c2_mfd, c2_name = self.sb.attach_pty("int-alpha")
            sw_proc2: subprocess.Popen[bytes] | None = None
            try:
                sw_env2 = {**self.sw_env, "IDE_CLIENT": c2_name}
                sw_proc = subprocess.Popen([ide_bin, "switch", "subc-ws"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
                sw_proc2 = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=sw_env2)
                both_sw = wait_until(
                    lambda: (
                        sws
                        if len(sws := [s.strip() for s in self.sb.tmux_out("list-sessions", "-F", "#{session_name}").splitlines() if s.strip().startswith("ai-sw-")]) == 2
                        and all(
                            self.sb.tmux_out("display-message", "-p", "-t", f"={s}:", "#{session_attached}").strip() not in ("", "0")
                            and self.sb.tmux_out("show-options", "-qv", "-t", f"={s}:", "@ide_sw_selected_sess").strip() == "subc-ws"
                            for s in sws
                        )
                        else []
                    ),
                    timeout=6.0,
                )
                self.assertEqual(len(both_sw), 2)
                os.write(self.client_mfd, b"\x1bl")
                os.write(c2_mfd, b"\x1bl")
                ai_holder = wait_until(lambda: h if (h := self.sb.tmux_out("display-message", "-p", "-t", ws_subc["ai"], "#{session_name}").strip()) in both_sw else "", timeout=4.0)
                self.assertIn(ai_holder, both_sw)
                time.sleep(0.15)
                ai_holder = self.sb.tmux_out("display-message", "-p", "-t", ws_subc["ai"], "#{session_name}").strip()
                self.assertIn(ai_holder, both_sw)
                other_sw = both_sw[1] if both_sw[0] == ai_holder else both_sw[0]
                other_panes = self.sb.tmux_out("list-panes", "-t", f"={other_sw}:", "-F", "#{pane_id}\t#{@ide_sw_placeholder}").splitlines()
                self.assertEqual(len(other_panes), 2)
                self.assertTrue(any(ln.endswith("\t1") for ln in other_panes))
                other_cl = self.sb.tmux_out("show-options", "-qv", "-t", f"={other_sw}:", "@ide_sw_client").strip()
                if other_cl == c2_name:
                    os.write(c2_mfd, b"\x1bw")
                    assert sw_proc2 is not None
                    self.assertEqual(sw_proc2.wait(timeout=6.0), 0)
                    sw_proc2 = None
                    self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", ws_subc["ai"], "#{session_name}").strip(), ai_holder)
                    os.write(self.client_mfd, b"\x1bw")
                    assert sw_proc is not None
                    self.assertEqual(sw_proc.wait(timeout=6.0), 0)
                    sw_proc = None
                else:
                    os.write(self.client_mfd, b"\x1bw")
                    assert sw_proc is not None
                    self.assertEqual(sw_proc.wait(timeout=6.0), 0)
                    sw_proc = None
                    self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", ws_subc["ai"], "#{session_name}").strip(), ai_holder)
                    os.write(c2_mfd, b"\x1bw")
                    assert sw_proc2 is not None
                    self.assertEqual(sw_proc2.wait(timeout=6.0), 0)
                    sw_proc2 = None
                self.assertTrue(
                    wait_until(
                        lambda: self._active_sw_sess() == ""
                        and self.sb.tmux_out("display-message", "-p", "-t", ws_subc["ai"], "#{session_name}").strip() == "subc-ws"
                        and "@ide_sw_placeholder" not in self.sb.tmux_out("list-panes", "-s", "-t", "=subc-ws:", "-F", "#{?#{==:#{@ide_sw_placeholder},1},@ide_sw_placeholder,}"),
                        timeout=4.0,
                    )
                )
            finally:
                if sw_proc2 is not None and sw_proc2.poll() is None:
                    sw_proc2.kill()
                self.sb.tmux("detach-client", "-t", c2_name, check=False)
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=int-alpha", check=True)
            self.sb.run_cmd([ide_bin, "quit", "--force", "subc-ws"], env=down_env, check=False)

            # 12l: scroll & cursor preservation + hover mouse wheel scrolling
            winch_cnt_file = os.path.join(self.sb.root, "scroll_winch.cnt")
            scroll_ai_py = os.path.join(self.sb.root, "scroll_ai.py")
            with open(scroll_ai_py, "w", encoding="utf-8") as saf:
                saf.write(
                    "import signal, time\n"
                    f"cnt_p = {winch_cnt_file!r}\n"
                    "n = 0\n"
                    "with open(cnt_p, 'w') as cf: cf.write('0')\n"
                    "def _on_w(sig, frm):\n"
                    "    global n\n"
                    "    n += 1\n"
                    "    with open(cnt_p, 'w') as cf: cf.write(str(n))\n"
                    "signal.signal(signal.SIGWINCH, _on_w)\n"
                    "for i in range(1, 121):\n"
                    "    print(f'SCROLL_LINE_{i:03d}', flush=True)\n"
                    "while True:\n"
                    "    time.sleep(1)\n"
                )
            scroll_nvim_sock = os.path.join(self.sb.xdg_run, "nvim-ide-scroll-ws.sock")
            scroll_txt = os.path.join(self.sb.root, "scroll_doc.txt")
            with open(scroll_txt, "w", encoding="utf-8") as stf:
                stf.write("".join(f"doc line {i}\n" for i in range(1, 301)))
            has_nvim = shutil.which("nvim") is not None
            ed_scroll_cmd = f"nvim --clean --listen {shlex.quote(scroll_nvim_sock)} {shlex.quote(scroll_txt)}" if has_nvim else "exec sleep 300"
            ws_scroll = self.sb.make_ws("scroll-ws", ai_cmd=f"python3 -B {shlex.quote(scroll_ai_py)}", ed_cmd=ed_scroll_cmd, ai_cli="claude")
            if has_nvim:
                self.sb.tmux("set-option", "-q", "-t", "=scroll-ws:", "@ide_socket", scroll_nvim_sock, check=True)
            self.assertTrue(wait_until(lambda: "SCROLL_LINE_120" in self.sb.tmux_out("capture-pane", "-p", "-t", ws_scroll["ai"]), timeout=4.0))
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=scroll-ws", check=True)
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", "=scroll-ws:", "#{window_height}").strip() == "47", timeout=4.0))
            self.sb.tmux("copy-mode", "-t", ws_scroll["ai"], check=True)
            self.sb.tmux("send-keys", "-X", "-t", ws_scroll["ai"], "-N", "40", "scroll-up", check=True)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{scroll_position}").strip(), "40")
            orig_topline = ""
            if has_nvim:
                self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(scroll_nvim_sock, "line('$')", "300"), timeout=5.0))
                self.sb.tmux("select-pane", "-t", ws_scroll["ed"], check=True)
                self.sb.tmux("resize-pane", "-Z", "-t", ws_scroll["ed"], check=True)
                time.sleep(0.08)
                subprocess.run(
                    ["nvim", "--headless", "--server", scroll_nvim_sock, "--remote-expr", "execute(\"call winrestview({'topline': 150, 'lnum': 160, 'col': 0})\")"],
                    env=self.sb.base_env,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                    timeout=3,
                    check=True,
                )
                orig_topline = "150:160"
                self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(scroll_nvim_sock, "get(winsaveview(), 'topline', 0) . ':' . line('.')", orig_topline), timeout=3.0))

            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=int-alpha", check=True)
            ai_pty_path = self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_tty}").strip()
            expected_ai_wh = tuple(int(x) for x in self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_height}\t#{pane_width}").split("\t"))
            if ai_pty_path and os.path.exists(ai_pty_path):
                def _ai_pty_settled() -> bool:
                    with open(ai_pty_path, "rb", buffering=0) as pfh:
                        r_h, r_w, _, _ = struct.unpack("HHHH", fcntl.ioctl(pfh.fileno(), termios.TIOCGWINSZ, bytes(8)))
                    return (r_h, r_w) == expected_ai_wh

                self.assertTrue(wait_until(_ai_pty_settled, timeout=2.0))
            time.sleep(0.05)
            baseline_winch = read_text(winch_cnt_file).strip()
            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_scr = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_scr)
            os.write(self.client_mfd, b"scroll-ws")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_scr}:", "@ide_sw_selected_sess").strip() == "scroll-ws", timeout=4.0))
            os.write(self.client_mfd, b"\r")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "scroll-ws", timeout=4.0))
            self.assertEqual(read_text(winch_cnt_file).strip(), baseline_winch)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_in_mode}\t#{scroll_position}").strip(), "1\t40")
            if orig_topline:
                self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ed"], "#{window_zoomed_flag}").strip(), "1")
                self.assertTrue(self.sb.nvim_expr_eq(scroll_nvim_sock, "winsaveview().topline . ':' . line('.')", orig_topline))

            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=int-alpha", check=True)
            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_scr2 = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_scr2)
            os.write(self.client_mfd, b"scroll-ws")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_scr2}:", "@ide_sw_selected_sess").strip() == "scroll-ws", timeout=4.0))
            os.write(self.client_mfd, b"\x1bl")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{session_name}") == sw_sess_scr2
                    and self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_scr2}:", "#{pane_id}") == ws_scroll["ai"]
                    and self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{scroll_position}").strip() == "40",
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"\x1bh")
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{session_name}") == "scroll-ws", timeout=4.0))
            os.write(self.client_mfd, b"\x1bw")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_in_mode}\t#{scroll_position}").strip(), "1\t40")
            if orig_topline:
                self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ed"], "#{window_zoomed_flag}").strip(), "1")
                self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(scroll_nvim_sock, "get(winsaveview(), 'topline', 0) . ':' . line('.')", orig_topline), timeout=3.0))
            self.sb.tmux("send-keys", "-X", "-t", ws_scroll["ai"], "cancel", check=False)
            if orig_topline:
                self.sb.tmux("resize-pane", "-Z", "-t", ws_scroll["ed"], check=False)

            self.sb.tmux("source-file", TMUX_CONF_SRC, check=True)
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=scroll-ws", check=True)
            self.sb.tmux("select-pane", "-t", ws_scroll["ed"], check=True)
            ai_left_s, ai_top_s = (self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_left}\t#{pane_top}").split("\t") + ["0", "0"])[:2]
            wheel_col = int(ai_left_s or "0") + 3
            wheel_row = int(ai_top_s or "0") + 3
            os.write(self.client_mfd, f"\x1b[<64;{wheel_col};{wheel_row}M".encode("ascii"))
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_in_mode}\t#{scroll_position}").strip() == "1\t3", timeout=4.0))
            os.write(self.client_mfd, f"\x1b[<64;{wheel_col};{wheel_row}M".encode("ascii"))
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_in_mode}\t#{scroll_position}").strip() == "1\t6", timeout=4.0))
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=scroll-ws:", "#{pane_id}").strip(), ws_scroll["ed"])
            os.write(self.client_mfd, f"\x1b[<65;{wheel_col};{wheel_row}M".encode("ascii"))
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_in_mode}\t#{scroll_position}").strip() == "1\t3", timeout=4.0))
            os.write(self.client_mfd, f"\x1b[<65;{wheel_col};{wheel_row}M".encode("ascii"))
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", ws_scroll["ai"], "#{pane_in_mode}\t#{scroll_position}").strip() == "0", timeout=4.0))
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=scroll-ws:", "#{pane_id}").strip(), ws_scroll["ed"])

            if has_nvim and os.path.exists(scroll_nvim_sock):
                subprocess.run(["nvim", "--headless", "--server", scroll_nvim_sock, "--remote-send", "<C-\\><C-n><Cmd>qall!<CR>"], env=self.sb.base_env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=2, check=False)
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=int-alpha", check=True)
            self.sb.run_cmd([ide_bin, "quit", "--force", "scroll-ws"], env=down_env, check=False)
        finally:
            self._close_sw(sw_proc)

    def test_04_mono_tui_borders_80x24_non_posix_and_last_session_ctrl_x(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        sw_proc: subprocess.Popen[bytes] | None = None
        try:
            # 12m: IDE_PREVIEW_WHILE_WORKING=1
            t0_idle_prev = time.monotonic()
            r_idle_prev = self.sb.run_cmd([ide_bin, "_internal", "session-preview", "--follow", "int-alpha"], env={**self.sw_env, "IDE_PREVIEW_WHILE_WORKING": "1"}, check=True)
            self.assertLess(time.monotonic() - t0_idle_prev, 2.5)
            self.assertIn("Workspace:", r_idle_prev.stdout)
            self.sb.run_cmd([ide_bin, "state", "running", "int-alpha"], env=self.sw_env, check=True)
            wk_prev_proc = subprocess.Popen(
                [ide_bin, "_internal", "session-preview", "--follow", "int-alpha"],
                stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
                env={**self.sw_env, "IDE_PREVIEW_WHILE_WORKING": "1", "IDE_PREVIEW_INTERVAL": "0.06"},
            )
            try:
                time.sleep(0.35)
                self.assertIsNone(wk_prev_proc.poll())
                self.sb.run_cmd([ide_bin, "state", "idle", "int-alpha"], env=self.sw_env, check=True)
                wk_out, wk_err = wk_prev_proc.communicate(timeout=3.0)
                self.assertEqual(wk_prev_proc.returncode, 0)
                self.assertEqual(wk_err, "")
                self.assertIn("IDLE", wk_out)
            finally:
                if wk_prev_proc.poll() is None:
                    wk_prev_proc.kill()

            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env={**self.sw_env, "IDE_NERD_FONTS": "0"})
            sw_sess_mt = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_mt)
            mt_bfmt = self.sb.tmux_out("show-options", "-wv", "-t", f"={sw_sess_mt}:sessions", "pane-border-format")
            mt_act_b = self.sb.tmux_out("show-options", "-wv", "-t", f"={sw_sess_mt}:sessions", "pane-active-border-style")
            self.assertIn("[PREVIEW]", mt_bfmt)
            self.assertIn("[LIVE]", mt_bfmt)
            self.assertIn("#586e75", mt_act_b.lower())
            self.assertFalse(any(0xE000 <= ord(ch) <= 0xF8FF or ord(ch) >= 0xF0000 for ch in mt_bfmt))
            mt_fzf_p = self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_mt}:", "@ide_sw_fzf_pane").strip()
            os.write(self.client_mfd, b"\x1bOP")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_mt}:", "#{window_zoomed_flag}").strip() == "1"
                    and "Ack attention or open PR" in self.sb.tmux_out("capture-pane", "-p", "-t", mt_fzf_p),
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"q")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", f"={sw_sess_mt}:", "#{window_zoomed_flag}").strip() == "0"
                    and "IDE >" in self.sb.tmux_out("capture-pane", "-p", "-t", mt_fzf_p),
                    timeout=4.0,
                )
            )
            os.write(self.client_mfd, b"\x1bw")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None

            fcntl.ioctl(self.client_mfd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-c", self.client_name, "#{client_width}").strip() == "80", timeout=4.0))
            keys_80_proc = subprocess.Popen(["tmux", "display-keys-ide"], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.sw_env)
            time.sleep(0.15)
            os.write(self.client_mfd, b"q")
            _, keys_80_err = keys_80_proc.communicate(timeout=3.0)
            self.assertEqual(keys_80_proc.returncode, 0)
            self.assertEqual(keys_80_err, "")
            fcntl.ioctl(self.client_mfd, termios.TIOCSWINSZ, struct.pack("HHHH", 48, 160, 0, 0))
            wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-c", self.client_name, "#{client_width}").strip() == "160", timeout=4.0)

            twopane_ws_dir = os.path.join(self.sb.thome, "twopane-altn-ws")
            os.makedirs(twopane_ws_dir, exist_ok=True)
            stub_codex = os.path.join(self.sb.bin_dir, "codex")
            with open(stub_codex, "w", encoding="utf-8") as scf:
                scf.write("#!/bin/sh\nexec sleep 300\n")
            os.chmod(stub_codex, 0o755)
            sw_proc = subprocess.Popen([ide_bin, "--2pane", "--agent", "codex", "-s", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=self.sw_env)
            sw_sess_2p = wait_until(self._sw_ready, timeout=6.0)
            self.assertTrue(sw_sess_2p)
            fzf_2p = self.sb.tmux_out("show-options", "-qv", "-t", f"={sw_sess_2p}:", "@ide_sw_fzf_pane").strip()
            os.write(self.client_mfd, b"\x1bn")
            self.assertTrue(wait_until(lambda: "New IDE >" in self.sb.tmux_out("capture-pane", "-p", "-t", fzf_2p), timeout=4.0))
            os.write(self.client_mfd, b"twopane-altn-ws")
            time.sleep(0.15)
            os.write(self.client_mfd, b"\r")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux("has-session", "-t", "=twopane-altn-ws", check=False).returncode == 0
                    and self.sb.tmux_out("show-options", "-qv", "-t", "=twopane-altn-ws:", "@ide_layout_mode") == "2pane"
                    and self.sb.tmux_out("show-options", "-qv", "-t", "=twopane-altn-ws:", "@ide_ai_cli") == "codex",
                    timeout=4.0,
                )
            )
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=int-alpha", check=True)
            self.sb.run_cmd([ide_bin, "quit", "--force", "twopane-altn-ws"], env=down_env, check=False)
            os.unlink(stub_codex)
            shutil.rmtree(twopane_ws_dir, ignore_errors=True)

            false_sh = shutil.which("false") or "/bin/false"
            nosh_pane = self.sb.tmux_out(
                "new-window",
                "-d",
                "-P",
                "-F",
                "#{pane_id}",
                "-t",
                "=plain-non-ide",
                "-n",
                "fzf-nosh",
                "-e", f"HOME={self.sb.thome}",
                "-e", f"PATH={self.sb.base_env['PATH']}",
                "-e", f"XDG_CONFIG_HOME={self.sb.xdg_cfg}",
                "-e", f"XDG_CACHE_HOME={self.sb.xdg_cache}",
                "-e", f"XDG_RUNTIME_DIR={self.sb.xdg_run}",
                "-e", "IDE_NO_POPUP=1",
                "-e", f"IDE_FZF_BIN={self.real_fzf_bin}",
                "-e", f"SHELL={false_sh}",
                f"{shlex.quote(ide_bin)} switch int-alpha",
            )
            try:
                self.assertTrue(wait_until(lambda: "Workspace:" in self.sb.tmux_out("capture-pane", "-p", "-t", nosh_pane), timeout=5.0))
                self.sb.tmux("send-keys", "-t", nosh_pane, "M-w", check=False)
            finally:
                self.sb.tmux("kill-window", "-t", nosh_pane, check=False)

            old_fzf_dir = os.path.join(self.sb.root, "old_fzf_044")
            os.makedirs(old_fzf_dir, exist_ok=True)
            old_fzf_bin = os.path.join(old_fzf_dir, "fzf")
            with open(old_fzf_bin, "w", encoding="utf-8") as ofh:
                ofh.write(
                    '#!/bin/sh\nif [ "$1" = "--version" ]; then printf "0.44.1 (ubuntu)\\n"; exit 0; fi\n'
                    f'exec {shlex.quote(self.real_fzf_bin)} "$@"\n'
                )
            os.chmod(old_fzf_bin, 0o755)
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=int-alpha", check=True)
            self.sb.run_cmd([ide_bin, "quit", "--force", "alpha-ws", "beta-ws", "gamma-ws"], env=down_env, check=False)
            sw_proc = subprocess.Popen([ide_bin, "switch", "int-alpha"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env={**self.sw_env, "IDE_FZF_BIN": old_fzf_bin})
            self.assertTrue(wait_until(self._sw_ready, timeout=6.0))
            os.write(self.client_mfd, b"\x18")
            assert sw_proc is not None
            self.assertEqual(sw_proc.wait(timeout=6.0), 0)
            sw_proc = None
            self.assertTrue(
                wait_until(
                    lambda: self._active_sw_sess() == ""
                    and self.sb.tmux("has-session", "-t", "=int-alpha", check=False).returncode != 0
                    and self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "plain-non-ide",
                    timeout=4.0,
                )
            )
            self.assertIsNone(self.client_proc.poll())
        finally:
            self._close_sw(sw_proc)
            self.sb.run_cmd([ide_bin, "quit", "--force", "int-alpha", "int-beta", "subb-ws", "subc-ws", "twopane-altn-ws"], env=down_env, check=False)


class TestResponsiveAndWorkspaceLifecycle(unittest.TestCase):
    """Sections 21 and 22: responsive tiers, Stop/presence-lock, ide new/agent, reload, and keybinds."""

    sb: FleetSandbox

    @classmethod
    def setUpClass(cls) -> None:
        require_tmux()
        cls.sb = FleetSandbox()
        cls.sb.setup_boot_sessions()

    @classmethod
    def tearDownClass(cls) -> None:
        if hasattr(cls, "sb"):
            cls.sb.cleanup()

    def test_01_responsive_tui_stop_payloads_and_presence_lock(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        stub_agy = os.path.join(self.sb.bin_dir, "agy")
        with open(stub_agy, "w", encoding="utf-8") as saf:
            saf.write("#!/bin/sh\nexec sleep 300\n")
        os.chmod(stub_agy, 0o755)

        resp_ws = os.path.join(self.sb.root, "deeply-nested-workspace-parent", "another-long-segment", "resp-svc")
        os.makedirs(resp_ws, exist_ok=True)
        self.sb.run_cmd([ide_bin, "--detach", resp_ws], env=down_env, check=True)
        try:
            resp_ai_pane = self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_pane")
            resp_tm_pane = self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_term_pane")
            self.assertTrue(
                wait_until(
                    lambda: self.sb.tmux_out("display-message", "-p", "-t", resp_ai_pane, "#{pane_current_command}") not in ("", "sh", "bash", "zsh", "dash", "ksh"),
                    timeout=5.0,
                )
            )
            self.sb.run_cmd([ide_bin, "state", "running", "resp-svc"], env=down_env, check=True)
            subprocess.run([ide_bin, "state", "done", "resp-svc"], input='{"terminationReason":"USER_CANCELED"}\n', text=True, env=down_env, capture_output=True, check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state"), "idle")
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_attn"), "0")

            self.sb.run_cmd([ide_bin, "state", "running", "resp-svc"], env=down_env, check=True)
            saved_ts = str(int(time.time()) - 420)
            self.sb.tmux("set-option", "-q", "-t", "=resp-svc:", "@ide_ai_state_ts", saved_ts, check=True)
            for st_cmd, child_json in (
                ("idle", '{"conversationId":"sub-1","parentConversationId":"main-1","rootConversationId":"main-1"}'),
                ("done", '{"conversationId":"sub-1","parentConversationId":"main-1","rootConversationId":"main-1","terminationReason":"NO_TOOL_CALL","fullyIdle":true}'),
                ("done", '{"conversationId":"wf-1","parentConversationId":"","rootConversationId":"main-1","terminationReason":"NO_TOOL_CALL","fullyIdle":true}'),
                ("approval", '{"conversationId":"b-1","isBattleMode":true}'),
            ):
                subprocess.run([ide_bin, "state", st_cmd, "resp-svc"], input=child_json + "\n", text=True, env=down_env, capture_output=True, check=True)
                self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state"), "running")
                self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state_ts"), saved_ts)
                self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_attn"), "0")

            subprocess.run(
                [ide_bin, "state", "done", "resp-svc"],
                input='{"conversationId":"main-1","terminationReason":"NO_TOOL_CALL","fullyIdle":false}\n',
                text=True,
                env=down_env,
                capture_output=True,
                check=True,
            )
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state"), "running")
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state_ts"), saved_ts)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_attn"), "0")

            big_stop_payload = '{"conversationId":"main-1","finalModelOutput":"' + ("a" * 1200000) + '","fullyIdle":false,"terminationReason":"NO_TOOL_CALL"}\n'
            subprocess.run([ide_bin, "state", "done", "resp-svc"], input=big_stop_payload, text=True, env=down_env, capture_output=True, check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state"), "running")

            resp_tm_env = self.sb.sess_env("resp-svc", resp_tm_pane)
            subprocess.run([ide_bin, "state", "done"], input='{"conversationId":"shell-cli","terminationReason":"NO_TOOL_CALL","fullyIdle":true}\n', text=True, env=resp_tm_env, capture_output=True, check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state"), "running")

            fake_app_data = os.path.join(self.sb.root, "fake-agy-data")
            fake_pres = os.path.join(fake_app_data, "presence")
            os.makedirs(fake_pres, exist_ok=True)
            fg_lock_path = os.path.join(fake_pres, "fg-conv.lock")
            with open(fg_lock_path, "wb") as fg_lock_fh:
                fcntl.flock(fg_lock_fh.fileno(), fcntl.LOCK_EX | fcntl.LOCK_NB)
                for extra_proc_env in ({}, {"IDE_PROC_ROOT": os.path.join(self.sb.root, "no-proc")}):
                    subprocess.run(
                        [ide_bin, "state", "done", "resp-svc"],
                        input=json.dumps({
                            "conversationId": "bg-hidden-conv",
                            "transcriptPath": os.path.join(fake_app_data, "brain", "bg-hidden-conv", "transcript.jsonl"),
                            "terminationReason": "NO_TOOL_CALL",
                            "fullyIdle": True,
                        }) + "\n",
                        text=True,
                        env={**down_env, **extra_proc_env},
                        capture_output=True,
                        check=True,
                    )
                    self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state"), "running")
                subprocess.run(
                    [ide_bin, "state", "done", "resp-svc"],
                    input=json.dumps({
                        "conversationId": "fg-conv",
                        "transcriptPath": os.path.join(fake_app_data, "brain", "fg-conv", "transcript.jsonl"),
                        "terminationReason": "ERROR",
                        "error": "RESOURCE_EXHAUSTED: HTTP 429 quota exceeded",
                        "fullyIdle": True,
                    }) + "\n",
                    text=True,
                    env=down_env,
                    capture_output=True,
                    check=True,
                )
                self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state"), "quota")
                self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_attn"), "0")
                self.assertIn("RESOURCE_EXHAUSTED", self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_msg"))

            self.sb.run_cmd([ide_bin, "state", "idle"], env=resp_tm_env, check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_state"), "idle")
            self.assertNotEqual(resp_ai_pane, resp_tm_pane)

            piped_list = self.sb.run_cmd([ide_bin, "list"], env=down_env, check=True).stdout
            narrow_list = self.sb.run_cmd([ide_bin, "list"], env={**down_env, "IDE_LIST_COLUMNS": "76"}, check=True).stdout
            self.assertIn("deeply-nested-workspace-parent/another-long-segment/resp-svc", piped_list)
            for n_ln in narrow_list.splitlines():
                self.assertLessEqual(_vw_chk(n_ln), 76)
            self.assertTrue(any("/resp-svc" in n_ln and "…" in n_ln for n_ln in narrow_list.splitlines()))

            r_mfd, r_sfd = pty.openpty()
            fcntl.ioctl(r_sfd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
            r_proc = subprocess.Popen(
                ["tmux", "attach-session", "-t", "=resp-svc"],
                stdin=r_sfd,
                stdout=r_sfd,
                stderr=r_sfd,
                env=down_env,
                close_fds=True,
                preexec_fn=lambda fd=r_sfd: set_ctty(fd),
            )
            os.close(r_sfd)
            try:
                cl80 = ""
                for _ in range(40):
                    drain_pty(r_mfd)
                    cl80 = self.sb.tmux_out("list-clients", "-t", "=resp-svc", "-F", "#{client_name} #{client_width}").strip()
                    if cl80.endswith(" 80"):
                        break
                    time.sleep(0.05)
                self.assertTrue(cl80.endswith(" 80"))
                cl80_name = cl80.split()[0]
                wcur_80 = _strip_tags(self.sb.tmux_out("display-message", "-p", "-c", cl80_name, "-t", "=resp-svc:ide", "#{E:window-status-current-format}"))
                sleft_80 = _strip_tags(self.sb.tmux_out("display-message", "-p", "-c", cl80_name, "-t", "=resp-svc:ide", "#{E:status-left}"))
                sright_80 = _strip_tags(self.sb.tmux_out("display-message", "-p", "-c", cl80_name, "-t", "=resp-svc:ide", "#{E:status-right}"))
                self.assertNotIn("(Alt+a)", wcur_80)
                self.assertNotIn("(Alt+e)", wcur_80)
                self.assertNotIn("(Alt+w)", sright_80)
                self.assertNotIn("Help", sright_80)
                self.assertLessEqual(_vw_chk(sleft_80) + _vw_chk(wcur_80) + _vw_chk(sright_80), 80)

                fcntl.ioctl(r_mfd, termios.TIOCSWINSZ, struct.pack("HHHH", 30, 100, 0, 0))
                os.kill(r_proc.pid, signal.SIGWINCH)
                for _ in range(40):
                    drain_pty(r_mfd)
                    if self.sb.tmux_out("display-message", "-p", "-c", cl80_name, "#{client_width}").strip() == "100":
                        break
                    time.sleep(0.05)
                wcur_100 = _strip_tags(self.sb.tmux_out("display-message", "-p", "-c", cl80_name, "-t", "=resp-svc:ide", "#{E:window-status-current-format}"))
                sright_100 = _strip_tags(self.sb.tmux_out("display-message", "-p", "-c", cl80_name, "-t", "=resp-svc:ide", "#{E:status-right}"))
                self.assertIn("(Alt+a)", wcur_100)
                self.assertIn("(Alt+e)", wcur_100)
                self.assertNotIn("(Alt+w)", sright_100)
                self.assertNotIn("Help", sright_100)

                os.write(r_mfd, b"\x1b[O")
                for _ in range(30):
                    drain_pty(r_mfd)
                    if "focused" not in self.sb.tmux_out("display-message", "-p", "-c", cl80_name, "#{client_flags}"):
                        break
                    time.sleep(0.03)
                self.sb.tmux("select-pane", "-t", "=resp-svc:ide.1", check=True)
                self.sb.run_cmd([ide_bin, "state", "done", "resp-svc"], env=down_env, check=True)
                self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_attn"), "1")
                self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "resp-svc")
                sright_self_attn = _strip_tags(self.sb.tmux_out("display-message", "-p", "-c", cl80_name, "-t", "=resp-svc:ide", "#{E:status-right}"))
                self.assertNotIn("resp-svc", sright_self_attn)
                os.write(r_mfd, b"\x1b[I")
                for _ in range(40):
                    drain_pty(r_mfd)
                    if self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary") == "":
                        break
                    time.sleep(0.05)
                self.assertIn(self.sb.tmux_out("show-options", "-qv", "-t", "=resp-svc:", "@ide_ai_attn"), ("", "0"))
                self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "")
            finally:
                try:
                    os.close(r_mfd)
                except OSError:
                    pass
                r_proc.terminate()
                try:
                    r_proc.wait(timeout=2.0)
                except Exception:
                    r_proc.kill()
        finally:
            self.sb.run_cmd([ide_bin, "quit", "--force", "resp-svc"], env=down_env, check=False)

    def test_02_workspace_creation_agent_reload_and_keybind_drift(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        for nm in ("agy", "claude", "codex"):
            sp = os.path.join(self.sb.bin_dir, nm)
            with open(sp, "w", encoding="utf-8") as sbf:
                sbf.write("#!/bin/sh\nexec sleep 300\n")
            os.chmod(sp, 0o755)

        r_trav = self.sb.run_cmd([ide_bin, "new", "-d", "../escape-attempt"], env=down_env, check=False)
        self.assertNotEqual(r_trav.returncode, 0)
        self.assertTrue(".." in r_trav.stderr or "outside" in r_trav.stderr)

        def_created_ws = os.path.join(self.sb.thome, "mkdir-home-ws")
        self.sb.run_cmd([ide_bin, "new", "-d", "mkdir-home-ws"], env={**down_env, "IDE_LINK_RULES": os.path.join(self.sb.root, "no_rules.sh")}, check=True)
        self.assertTrue(os.path.isdir(def_created_ws))
        self.assertEqual(self.sb.tmux("has-session", "-t", "=mkdir-home-ws", check=False).returncode, 0)

        custom_parent = os.path.join(self.sb.root, "custom-ws-parent")
        os.makedirs(custom_parent, exist_ok=True)
        parent_created_ws = os.path.join(custom_parent, "parent-child-ws")
        self.sb.run_cmd(
            [ide_bin, "-n", "-d", "--2pane", "--agent", "claude", "parent-child-ws"],
            env={**down_env, "IDE_WORKSPACE_PARENT": custom_parent, "IDE_LINK_RULES": os.path.join(self.sb.root, "no_rules.sh")},
            check=True,
        )
        self.assertTrue(os.path.isdir(parent_created_ws))
        self.assertEqual(self.sb.tmux("has-session", "-t", "=parent-child-ws", check=False).returncode, 0)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=parent-child-ws:", "@ide_layout_mode"), "2pane")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=parent-child-ws:", "@ide_ai_cli"), "claude")

        comment_rules = os.path.join(self.sb.root, "comment_create_rules.sh")
        with open(comment_rules, "w", encoding="utf-8") as crf:
            crf.write("# Optional hook: ide_create_workspace NAME\n")
        comment_ws = os.path.join(custom_parent, "comment-fb-ws")
        self.sb.run_cmd([ide_bin, "new", "-d", "comment-fb-ws"], env={**down_env, "IDE_WORKSPACE_PARENT": custom_parent, "IDE_LINK_RULES": comment_rules}, check=True)
        self.assertTrue(os.path.isdir(comment_ws))
        self.assertEqual(self.sb.tmux("has-session", "-t", "=comment-fb-ws", check=False).returncode, 0)

        hook_root = os.path.join(self.sb.root, "hook-provisioned")
        os.makedirs(hook_root, exist_ok=True)
        hook_rules = os.path.join(self.sb.root, "create_hook_rules.sh")
        hook_arg_log = os.path.join(self.sb.root, "create_hook_arg.log")
        with open(hook_rules, "w", encoding="utf-8") as hrf:
            hrf.write(
                "ide_create_workspace() {\n"
                f"  printf '%s\\n' \"$1\" >> {shlex.quote(hook_arg_log)}\n"
                '  if [ "$1" = "fail-ws" ]; then\n'
                "    echo 'Simulated VCS provisioning error' >&2\n"
                "    return 1\n"
                "  fi\n"
                "  echo 'Provisioning workspace checkout...'\n"
                f'  d={shlex.quote(hook_root)}/"$1"\n'
                '  mkdir -p "$d/src"\n'
                '  printf \'%s\\n\' "$d"\n'
                "}\n"
            )
        r_hook_fail = self.sb.run_cmd([ide_bin, "new", "-d", "fail-ws"], env={**down_env, "IDE_LINK_RULES": hook_rules}, check=False)
        self.assertNotEqual(r_hook_fail.returncode, 0)
        self.assertIn("Simulated VCS provisioning error", r_hook_fail.stderr)
        self.assertFalse(os.path.exists(os.path.join(self.sb.thome, "fail-ws")))
        self.assertNotEqual(self.sb.tmux("has-session", "-t", "=fail-ws", check=False).returncode, 0)

        self.sb.run_cmd([ide_bin, "new", "-d", "hooked-ws"], env={**down_env, "IDE_LINK_RULES": hook_rules}, check=True)
        self.assertTrue(os.path.isdir(os.path.join(hook_root, "hooked-ws", "src")))
        self.assertEqual(self.sb.tmux("has-session", "-t", "=hooked-ws", check=False).returncode, 0)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=hooked-ws:", "@ide_workdir"), os.path.realpath(os.path.join(hook_root, "hooked-ws")))
        self.assertEqual(read_text(hook_arg_log).splitlines(), ["fail-ws", "hooked-ws"])

        # Interactive PTY test of `ide new`
        pty_new_m, pty_new_s = pty.openpty()
        fcntl.ioctl(pty_new_s, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
        p_new_pty = subprocess.Popen(
            [ide_bin, "new", "-d"],
            stdin=pty_new_s,
            stdout=pty_new_s,
            stderr=pty_new_s,
            env={**down_env, "TMUX_PANE": "", "IDE_WORKSPACE_PARENT": custom_parent, "IDE_LINK_RULES": os.path.join(self.sb.root, "no_rules.sh")},
            close_fds=True,
            preexec_fn=lambda fd=pty_new_s: set_ctty(fd),
        )
        os.close(pty_new_s)
        pty_new_buf = bytearray()
        try:
            dl_new = time.monotonic() + 4.0
            while time.monotonic() < dl_new and b"New IDE >" not in pty_new_buf:
                if select.select([pty_new_m], [], [], 0.05)[0]:
                    pty_new_buf.extend(os.read(pty_new_m, 4096))
            self.assertIn(b"New IDE >", pty_new_buf)
            self.assertIn(b"New IDE Workspace", pty_new_buf)
            os.write(pty_new_m, b"pty-bad\x1b[1;3D\x1b[3~\x1b[3~\x1b[3~ws\t\x1b[50;3u\r")
            dl_fin = time.monotonic() + 6.0
            while time.monotonic() < dl_fin and p_new_pty.poll() is None:
                if select.select([pty_new_m], [], [], 0.05)[0]:
                    try:
                        pty_new_buf.extend(os.read(pty_new_m, 4096))
                    except OSError:
                        break
            self.assertEqual(p_new_pty.wait(timeout=3.0), 0)
        finally:
            try:
                os.close(pty_new_m)
            except OSError:
                pass
        self.assertTrue(os.path.isdir(os.path.join(custom_parent, "pty-ws")))
        self.assertEqual(self.sb.tmux("has-session", "-t", "=pty-ws", check=False).returncode, 0)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=pty-ws:", "@ide_ai_cli"), "claude")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=pty-ws:", "@ide_layout_mode"), "2pane")

        with open(os.path.join(parent_created_ws, "README.md"), "w", encoding="utf-8") as fh:
            fh.write("# Demo\n")
        dp_out = self.sb.run_cmd(
            [ide_bin, "_internal", "dir-preview", "--", parent_created_ws],
            env={**down_env, "FZF_PREVIEW_COLUMNS": "44", "FZF_PREVIEW_LINES": "14", "IDE_NERD_FONTS": "0", "NO_COLOR": "1"},
            check=True,
        ).stdout
        self.assertIn("parent-child-ws", dp_out)
        self.assertIn("active: claude", dp_out)
        self.assertIn("README.md", dp_out)
        self.assertNotIn("\x1b[", dp_out)
        for dp_ln in dp_out.splitlines():
            self.assertLessEqual(_vw_chk(dp_ln), 44)

        self.sb.run_cmd([ide_bin, "state", "quota", "mkdir-home-ws"], env=down_env, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=mkdir-home-ws:", "@ide_ai_state"), "quota")
        self.sb.run_cmd([ide_bin, "agent", "codex", "mkdir-home-ws"], env=down_env, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=mkdir-home-ws:", "@ide_ai_cli"), "codex")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=mkdir-home-ws:", "@ide_ai_state"), "")
        self.sb.run_cmd([ide_bin, "agent", "restart", "mkdir-home-ws"], env=down_env, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=mkdir-home-ws:", "@ide_ai_cli"), "codex")

        pty_ag_m, pty_ag_s = pty.openpty()
        fcntl.ioctl(pty_ag_s, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
        p_ag_pty = subprocess.Popen(
            [ide_bin, "agent", "mkdir-home-ws"],
            stdin=pty_ag_s,
            stdout=pty_ag_s,
            stderr=pty_ag_s,
            env={**down_env, "TMUX_PANE": "", "IDE_ASCII": "1", "NO_COLOR": "1"},
            close_fds=True,
            preexec_fn=lambda fd=pty_ag_s: set_ctty(fd),
        )
        os.close(pty_ag_s)
        pty_ag_buf = bytearray()
        try:
            dl_ag = time.monotonic() + 4.0
            while time.monotonic() < dl_ag and b"> 1. Restart codex" not in pty_ag_buf:
                if select.select([pty_ag_m], [], [], 0.05)[0]:
                    try:
                        pty_ag_buf.extend(os.read(pty_ag_m, 4096))
                    except OSError:
                        break
            ag_txt = pty_ag_buf.decode("utf-8", errors="replace")
            self.assertIn("+- AI Agent | mkdir-home-ws", ag_txt)
            self.assertIn("---+", ag_txt)
            self.assertIn("> 1. Restart codex", ag_txt)
            self.assertIn("3. Switch to claude", ag_txt)
            self.assertIn(" | ", ag_txt)
            self.assertFalse(any(g in ag_txt for g in ("╭", "│", "▸", "·")))
            os.write(pty_ag_m, b"3")
            dl_ag_fin = time.monotonic() + 6.0
            while time.monotonic() < dl_ag_fin and p_ag_pty.poll() is None:
                if select.select([pty_ag_m], [], [], 0.05)[0]:
                    try:
                        pty_ag_buf.extend(os.read(pty_ag_m, 4096))
                    except OSError:
                        break
            self.assertEqual(p_ag_pty.wait(timeout=3.0), 0)
        finally:
            try:
                os.close(pty_ag_m)
            except OSError:
                pass
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=mkdir-home-ws:", "@ide_ai_cli"), "claude")

        self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "mkdir-home-ws"], env=down_env, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=mkdir-home-ws:", "@ide_ai_parked"), "1")
        self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "mkdir-home-ws"], env=down_env, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=mkdir-home-ws:", "@ide_ai_parked"), "0")
        ed_p_mk = self.sb.tmux_out("show-options", "-qv", "-t", "=mkdir-home-ws:", "@ide_editor_pane").strip()
        self.sb.tmux("copy-mode", "-t", ed_p_mk, check=True)
        sright_copy = _strip_tags(self.sb.tmux_out("display-message", "-p", "-t", ed_p_mk, "#{E:status-right}"))
        self.assertIn("a send to AI", sright_copy)
        self.sb.tmux("send-keys", "-t", ed_p_mk, "-X", "cancel", check=True)

        self.sb.run_cmd([ide_bin, "quit", "--force", "mkdir-home-ws", "parent-child-ws", "comment-fb-ws", "hooked-ws", "pty-ws"], env=down_env, check=False)

        # 22f: @ide_tmux_conf_ver reload, v1->v2 migration, 2-cell holiday icon click, lint_keybinds drift, card dedup, and unzoom before pane_w
        reload_home = os.path.join(self.sb.root, "reload-home")
        os.makedirs(os.path.join(reload_home, ".config", "home-settings"), exist_ok=True)
        home_tmux_conf = os.path.join(reload_home, ".tmux.conf")
        shutil.copyfile(TMUX_CONF_SRC, home_tmux_conf)
        legacy_v1_theme = os.path.join(reload_home, ".config", "home-settings", "tmux-theme.conf")
        with open(legacy_v1_theme, "w", encoding="utf-8") as lvf:
            lvf.write('# Generated by bin/theme — legacy v1\nset -g status-right "POISON_V1_ALT_S"\n')

        for rem_s in list(self.sb.tmux_out("list-sessions", "-F", "#{session_name}").splitlines()):
            if rem_s.strip() and rem_s.strip() != "plain-non-ide":
                self.sb.tmux("kill-session", "-t", f"={rem_s.strip()}", check=False)
        if self.sb.tmux("has-session", "-t", "=plain-non-ide", check=False).returncode != 0:
            self.sb.tmux("new-session", "-d", "-s", "plain-non-ide", "sleep 300", check=True)

        with open(home_tmux_conf, "a", encoding="utf-8") as htf:
            htf.write('\nset -gq @test_zero_sess_refresh "reloaded_zero_ok"\n')
        ref0 = self.sb.run_cmd([ide_bin, "refresh"], env={**down_env, "HOME": reload_home, "XDG_CONFIG_HOME": os.path.join(reload_home, ".config")}, check=True)
        self.assertIn("No active IDE sessions.", ref0.stdout)
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@test_zero_sess_refresh"), "reloaded_zero_ok")
        self.assertNotIn("POISON_V1_ALT_S", self.sb.tmux_out("show-options", "-gqv", "status-right"))

        ver_ws = os.path.join(reload_home, "ver-reload-ws")
        os.makedirs(ver_ws, exist_ok=True)
        with open(home_tmux_conf, "a", encoding="utf-8") as htf:
            htf.write('\nset -gq @test_mtime_auto_reload "auto_reloaded_v2"\n')
        self.sb.run_cmd([ide_bin, "--detach", ver_ws], env={**down_env, "HOME": reload_home, "XDG_CONFIG_HOME": os.path.join(reload_home, ".config")}, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@test_mtime_auto_reload"), "auto_reloaded_v2")
        self.sb.tmux("set-option", "-gq", "@hs_session_icon", "🎃", check=True)
        self.sb.run_cmd([ide_bin, "_internal", "status-click", "42", "ver-reload-ws"], env={**down_env, "HOME": reload_home}, check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=ver-reload-ws:", "#{@ide_role}"), "editor")
        self.sb.tmux("set-option", "-gq", "@hs_session_icon", "", check=True)
        self.sb.run_cmd([ide_bin, "quit", "--force", "ver-reload-ws"], env={**down_env, "HOME": reload_home}, check=False)

        theme_bin_path = str(REPO_ROOT / "bin" / "theme")
        self.sb.run_cmd([theme_bin_path, "--set", "nord", "--no-live"], env={**down_env, "HOME": reload_home, "XDG_CONFIG_HOME": os.path.join(reload_home, ".config")}, check=True)
        with open(legacy_v1_theme, "w", encoding="utf-8") as lvf:
            lvf.write('# Generated by bin/theme — legacy v1 nord\nset -g status-right "POISON_V1_ALT_S"\n')
        active_gt_kb = os.path.join(reload_home, ".config", "home-settings", "active", "ghostty", "keybinds.conf")
        if os.path.lexists(active_gt_kb):
            os.unlink(active_gt_kb)
        self.sb.run_cmd([ide_bin, "--detach", ver_ws], env={**down_env, "HOME": reload_home, "XDG_CONFIG_HOME": os.path.join(reload_home, ".config")}, check=True)
        self.assertEqual(read_text(legacy_v1_theme).splitlines()[0].strip(), "# tmux-theme-v2")
        self.assertTrue(os.path.islink(active_gt_kb))
        self.assertIn("#3B4252", self.sb.tmux_out("show-options", "-gqv", "status-style"))
        self.assertNotIn("POISON_V1_ALT_S", self.sb.tmux_out("show-options", "-gqv", "status-right"))
        self.sb.run_cmd([theme_bin_path, "--set", "solarized-dark", "--no-live"], env={**down_env, "HOME": reload_home, "XDG_CONFIG_HOME": os.path.join(reload_home, ".config")}, check=True)
        self.sb.tmux("source-file", TMUX_CONF_SRC, check=True)
        self.sb.run_cmd([ide_bin, "quit", "--force", "ver-reload-ws"], env={**down_env, "HOME": reload_home}, check=False)

        lint_dir = str(REPO_ROOT / "tests" / "lint")
        sys.path.insert(0, lint_dir)
        try:
            from lint_keybinds import lint_keybinds as run_lint_kb  # type: ignore[import-not-found]
        finally:
            if sys.path and sys.path[0] == lint_dir:
                sys.path.pop(0)
        self.assertEqual(run_lint_kb(str(REPO_ROOT)), [])

        bad_kb_root = os.path.join(self.sb.root, "bad-kb-repo")
        os.makedirs(os.path.join(bad_kb_root, "bin"), exist_ok=True)
        os.makedirs(os.path.join(bad_kb_root, "dotfiles", ".config", "ghostty"), exist_ok=True)
        os.makedirs(os.path.join(bad_kb_root, "libexec"), exist_ok=True)
        os.makedirs(os.path.join(bad_kb_root, "internal", "layout"), exist_ok=True)
        shutil.copyfile(str(REPO_ROOT / "internal" / "layout" / "geometry.go"), os.path.join(bad_kb_root, "internal", "layout", "geometry.go"))
        os.symlink(str(REPO_ROOT / "libexec" / "theme_lib"), os.path.join(bad_kb_root, "libexec", "theme_lib"))
        drifted_tmux = (
            read_text(TMUX_CONF_SRC)
            .replace("(Alt+w)", "(Alt+s)", 1)
            .replace("bind -T copy-mode-vi M-z", "# dropped copy M-z", 1)
            + "\nbind -n -r C-h select-pane -L\nbind -T copy-mode-vi -r M-s send-keys -X cancel\n"
        )
        with open(os.path.join(bad_kb_root, "dotfiles", ".tmux.conf"), "w", encoding="utf-8") as f_tdst:
            f_tdst.write(drifted_tmux)
        real_km_json = subprocess.check_output([ide_bin, "_internal", "dump-keymap"], env={**down_env, "TMUX_PANE": ""}, text=True)
        drifted_km_json = real_km_json.replace('"Open IDE > "', '"New IDE > "', 1).replace('"Ctrl+x: quit"', '"Ctrl+d: quit"', 1)
        drifted_km_path = os.path.join(bad_kb_root, "drifted-keymap.json")
        with open(drifted_km_path, "w", encoding="utf-8") as f_dkm:
            f_dkm.write(drifted_km_json)
        bad_ide_bin = os.path.join(bad_kb_root, "bin", "ide")
        with open(bad_ide_bin, "w", encoding="utf-8") as f_ide_dst:
            f_ide_dst.write(
                "#!/usr/bin/env bash\n"
                f'if [ "${{1:-}}" = "_internal" ] && [ "${{2:-}}" = "dump-keymap" ]; then cat {shlex.quote(drifted_km_path)}; exit 0; fi\n'
                f'if [ "${{1:-}}" = "--help" ]; then {shlex.quote(ide_bin)} --help | sed "s/--2pane/--drifted-flag/"; exit 0; fi\n'
                f'if [ "${{1:-}}" = "keys" ]; then {shlex.quote(ide_bin)} keys | sed "s/Prefix+b/Pfx+b/"; exit 0; fi\n'
                f'exec {shlex.quote(ide_bin)} "$@"\n'
            )
        os.chmod(bad_ide_bin, 0o755)
        with open(os.path.join(bad_kb_root, "dotfiles", ".config", "ghostty", "config"), "w", encoding="utf-8") as f_gbad:
            f_gbad.write("keybind = ctrl+shift+t=new_tab\n")
        path_before_lint = list(sys.path)
        bad_kb_errs = "\n".join(run_lint_kb(bad_kb_root))
        self.assertEqual(sys.path, path_before_lint)
        for exp in (
            "'--help' output drifted",
            "inline 'keybind =' found",
            "missing Ghostty keybinds.conf",
            "non-uniform modifier 'Pfx+'",
            "advertised chord 'Alt+s' has no active root binding 'M-s'",
            "root binding 'M-z' missing matching 'bind -T copy-mode-vi M-z' parity",
            "forbidden root binding 'bind -n C-h'",
            "forbidden copy-mode-vi binding 'M-s'",
            "expected OpenDirPrompt == 'Open IDE > '",
            "quit.full_label ('Ctrl+d: quit') advertises 'ctrl-d'",
        ):
            self.assertIn(exp, bad_kb_errs)

        subprocess.run(
            [
                sys.executable,
                "-B",
                "-c",
                "import sys; sys.path.insert(0, sys.argv[1]); from lint_keybinds import lint_keybinds; "
                "assert lint_keybinds(sys.argv[2]); "
                "leaked = [k for k in sys.modules if k == 'theme_lib' or k.startswith('theme_lib.')]; "
                "assert not leaked, f'leaked modules: {leaked!r}'",
                lint_dir,
                bad_kb_root,
            ],
            env=self.sb.base_env,
            check=True,
        )

        # IDE_SWITCHER_SESSION omits duplicate inner title
        sw_new_m, sw_new_s = pty.openpty()
        fcntl.ioctl(sw_new_s, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
        p_sw_new = subprocess.Popen(
            [ide_bin, "new", "-d"],
            stdin=sw_new_s,
            stdout=sw_new_s,
            stderr=sw_new_s,
            env={**down_env, "TMUX_PANE": "", "IDE_SWITCHER_SESSION": "ai-sw-dedup-1", "IDE_WORKSPACE_PARENT": custom_parent},
            close_fds=True,
            preexec_fn=lambda fd=sw_new_s: set_ctty(fd),
        )
        os.close(sw_new_s)
        sw_new_buf = bytearray()
        try:
            dl_sw_new = time.monotonic() + 4.0
            while time.monotonic() < dl_sw_new and b"New IDE >" not in sw_new_buf:
                if select.select([sw_new_m], [], [], 0.05)[0]:
                    sw_new_buf.extend(os.read(sw_new_m, 4096))
            self.assertIn(b"New IDE >", sw_new_buf)
            self.assertNotIn(b"New IDE Workspace", sw_new_buf)
            os.write(sw_new_m, b"\x1b")
            self.assertEqual(p_sw_new.wait(timeout=3.0), 0)
        finally:
            try:
                os.close(sw_new_m)
            except OSError:
                pass

        # Returning via Esc from IDE_SW_START_ALT_O=1 unzooms BEFORE measuring pane_w
        unzoom_ws = os.path.join(self.sb.root, "unzoom-ws")
        os.makedirs(unzoom_ws, exist_ok=True)
        self.sb.run_cmd([ide_bin, "--detach", unzoom_ws], env=down_env, check=True)
        unzoom_fzf_log = os.path.join(self.sb.root, "unzoom-fzf.log")
        unzoom_fzf_bin = os.path.join(self.sb.root, "unzoom-fzf")
        sw_sock_path = os.path.join(self.sb.tmux_tmp, f"tmux-{os.getuid()}", "default")
        with open(unzoom_fzf_bin, "w", encoding="utf-8") as uzf:
            uzf.write(
                "#!/usr/bin/env python3\n"
                "import os, subprocess, sys\n"
                f"pw = subprocess.run(['tmux', '-S', {sw_sock_path!r}, 'display-message', '-p', '-t', '=ai-sw-uz-1:', '#{{window_zoomed_flag}}:#{{pane_width}}'], env={{**os.environ, 'TMUX': '', 'TMUX_PANE': ''}}, capture_output=True, text=True).stdout.strip()\n"
                "env_pw = os.environ.get('IDE_SESSIONS_PANE_W', '')\n"
                f"with open({unzoom_fzf_log!r}, 'a', encoding='utf-8') as lf:\n"
                "    lf.write(pw + ':' + env_pw + ' || ' + ' '.join(sys.argv[1:]) + '\\n')\n"
                "sys.exit(130)\n"
            )
        os.chmod(unzoom_fzf_bin, 0o755)
        uz_left = self.sb.tmux_out("new-session", "-d", "-P", "-F", "#{pane_id}", "-s", "ai-sw-uz-1", "-n", "sessions", "-x", "110", "-y", "34", "sleep 60").strip()
        self.sb.tmux("resize-window", "-t", "=ai-sw-uz-1:", "-x", "110", "-y", "34", check=True)
        self.sb.tmux("split-window", "-h", "-d", "-t", uz_left, "-l", "63", "sleep 60", check=True)
        self.sb.run_cmd(
            [ide_bin, "switch"],
            env={
                **self.sb.base_env,
                "IDE_FZF_BIN": unzoom_fzf_bin,
                "TMUX": f"{sw_sock_path},12345,0",
                "TMUX_PANE": uz_left,
                "IDE_SWITCHER_SESSION": "ai-sw-uz-1",
                "IDE_SW_START_ALT_O": "1",
            },
            check=False,
        )
        uz_calls = [ln for ln in read_text(unzoom_fzf_log).splitlines() if "--border-label=" in ln]
        self.assertEqual(len(uz_calls), 2)
        uz_info, _, uz_rest = uz_calls[1].partition(" || ")
        uz_m = re.search(r"--border-label=( .*? ) --border-label-pos=bottom", uz_rest)
        assert uz_m is not None
        uz_lbl = uz_m.group(1)
        self.assertEqual(uz_info, "0:46:46")
        self.assertLessEqual(_vw_chk(uz_lbl), 42)
        self.assertNotIn("Alt+", uz_lbl)
        self.assertNotIn("Ctrl+", uz_lbl)
        self.sb.run_cmd([ide_bin, "quit", "--force", "unzoom-ws"], env=down_env, check=False)

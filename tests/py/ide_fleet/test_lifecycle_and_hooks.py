"""Integration tests for AI lifecycle hooks, 5-tier urgency, notifications, PR badges, and F-02..F-13."""

from __future__ import annotations

import glob
import os
import pty
import re
import select
import shlex
import shutil
import subprocess
import time
import unicodedata
import unittest

from ide_fleet.harness import (
    FleetSandbox,
    REPO_ROOT,
    TMUX_CONF_SRC,
    drain_pty,
    read_text,
    require_nvim,
    require_tmux,
    wait_until,
)

ANSI_STRIP_RE = re.compile(r"\x1b(?:\[[0-9;?]*[A-Za-z~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[()][A-Z0-9])")


def _cell_w(text: str) -> int:
    total = 0
    for ch in text:
        cp = ord(ch)
        if 0xE000 <= cp <= 0xF8FF or 0xF0000 <= cp <= 0x10FFFF:
            total += 1
        elif cp >= 0x10000 or unicodedata.east_asian_width(ch) in ("W", "F"):
            total += 2
        elif not unicodedata.combining(ch):
            total += 1
    return total


class TestLifecycleAndHooks(unittest.TestCase):
    """Sections 8, 9, and 10 (F-02..F-13) lifecycle, hooks, urgency, and adversarial regressions."""

    sb: FleetSandbox
    ws_alpha: dict[str, str]
    ws_beta: dict[str, str]
    ws_gamma: dict[str, str]
    client_proc: subprocess.Popen[bytes]
    client_mfd: int
    client_name: str
    rules_file: str
    notify_hook_log: str
    os_notify_log: str
    mock_nsend: str
    browser_log: str
    mock_browser: str

    @classmethod
    def setUpClass(cls) -> None:
        require_tmux()
        cls.sb = FleetSandbox()
        cls.ws_alpha, cls.ws_beta, cls.ws_gamma, _ = cls.sb.setup_three_workspaces(bump_beta=False)
        cls.client_proc, cls.client_mfd, cls.client_name = cls.sb.attach_pty("alpha-ws")
        cls.rules_file = os.path.join(cls.sb.xdg_cfg, "ide", "links.sh")
        os.makedirs(os.path.dirname(cls.rules_file), exist_ok=True)
        cls.notify_hook_log = os.path.join(cls.sb.root, "ide_notify_hook.log")
        cls.os_notify_log = os.path.join(cls.sb.root, "os_notify.log")
        cls.mock_nsend = os.path.join(cls.sb.bin_dir, "notify-send")
        cls.browser_log = os.path.join(cls.sb.root, "browser_pr.log")
        cls.mock_browser = os.path.join(cls.sb.root, "mock-browser.sh")

    @classmethod
    def tearDownClass(cls) -> None:
        if hasattr(cls, "sb"):
            cls.sb.cleanup()

    def _read_pty_chunk(self, sec: float = 0.5) -> bytes:
        end_t = time.monotonic() + sec
        buf: list[bytes] = []
        while time.monotonic() < end_t:
            rdy, _, _ = select.select([self.client_mfd], [], [], max(0.01, end_t - time.monotonic()))
            if rdy:
                try:
                    buf.append(os.read(self.client_mfd, 65536))
                except OSError:
                    break
        return b"".join(buf)

    def _pump_pty(self, sec: float = 0.05) -> bool:
        self._read_pty_chunk(sec)
        return False

    def _wait_pty_text(self, needle: str, timeout: float = 3.0) -> str:
        end_t = time.monotonic() + timeout
        acc = bytearray()
        while time.monotonic() < end_t:
            rdy, _, _ = select.select([self.client_mfd], [], [], min(0.05, max(0.005, end_t - time.monotonic())))
            if rdy:
                try:
                    acc.extend(os.read(self.client_mfd, 65536))
                except OSError:
                    break
                txt = ANSI_STRIP_RE.sub("", acc.decode("utf-8", "replace"))
                if needle in txt:
                    return txt
        return ANSI_STRIP_RE.sub("", acc.decode("utf-8", "replace"))

    def _notif_base_env(self) -> dict[str, str]:
        return {
            **self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]),
            "DBUS_SESSION_BUS_ADDRESS": f"unix:path={os.path.join(self.sb.root, 'no-such-bus')}",
            "DISPLAY": ":99",
        }

    def test_01_hook_only_ai_state_and_top_bar_invariance(self) -> None:
        ide_bin = self.sb.ide_bin
        ide_go_files = sorted(
            glob.glob(os.path.join(str(REPO_ROOT), "cmd", "ide", "*.go"))
            + glob.glob(os.path.join(str(REPO_ROOT), "internal", "*", "*.go"))
        )
        combined_src = "\n".join(
            read_text(p)
            for p in [os.path.realpath(ide_bin), *ide_go_files]
            if not p.endswith("_test.go")
        )
        for banned in ("inspect_fleet_procs", "inspect_ai_viewport", "alert-bell", "--on-bell"):
            self.assertNotIn(banned, combined_src)

        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_alpha["ai"], "-c", self.ws_alpha["dir"], "/bin/sh -c 'sleep 300; :'", check=True)
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
        self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
        self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
        self.sb.tmux("select-pane", "-t", self.ws_gamma["ed"], check=True)
        drain_pty(self.client_mfd)

        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            self.ws_gamma["ai"],
            "-c",
            self.ws_gamma["dir"],
            "/bin/sh -c 'printf \"Allow tool execution? [Y/n] \\a\\n\"; sleep 300; :'",
            check=True,
        )
        self.assertTrue(wait_until(lambda: "Allow tool execution" in self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_gamma["ai"])))
        self.sb.run_cmd([ide_bin, "_internal", "refresh-attn"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertIn(self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_attn"), ("", "0"))
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_count"), "3")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_active"), "0")
        sright_idle = self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:status-right}")
        self.assertIn("range=user|fleet]#[fg=#839496,bg=#073642,nobold] 3 · 0 active (Alt+w)", sright_idle)

        strip_tags = lambda s: re.sub(r"#\[[^\]]*\]", "", s)
        wcur_neutral = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")
        self.sb.run_cmd([ide_bin, "state", "running", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        wcur_running = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_active"), "1")
        sright_active = self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:status-right}")
        self.assertIn("range=user|fleet]#[fg=#839496,bg=#073642,nobold] 3 · #[fg=#2AA198,bg=#073642,nobold]1 active#[fg=#839496,bg=#073642,nobold] (Alt+w)", sright_active)

        self.sb.run_cmd([ide_bin, "state", "done", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_state"), "done")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), "1")
        wcur_done = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")

        self.sb.run_cmd([ide_bin, "state", "quota", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_state"), "quota")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), "0")
        wcur_quota = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")

        self.sb.run_cmd([ide_bin, "state", "approval", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        wcur_approval = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")
        self.assertEqual(
            len({strip_tags(x) for x in (wcur_neutral, wcur_running, wcur_done, wcur_quota, wcur_approval)}),
            1,
        )
        self.assertIn("fg=#839496,bg=#073642,nobold]󰚩 codex (Alt+a)", wcur_neutral)
        self.assertIn("fg=#2AA198,bg=#073642,nobold]󰚩 codex (Alt+a)", wcur_running)
        self.assertIn("fg=#859900,bg=#073642,nobold]󰚩 codex (Alt+a)", wcur_done)
        self.assertIn("fg=#B58900,bg=#073642,nobold]󰚩 codex (Alt+a)", wcur_quota)
        self.assertIn("fg=#CB4B16,bg=#073642,nobold]󰚩 codex (Alt+a)", wcur_approval)

        self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ed"]), check=True)
        wpark_approval = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")
        self.sb.run_cmd([ide_bin, "state", "idle", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        wpark_neutral = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")
        self.sb.run_cmd([ide_bin, "state", "running", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        wpark_running = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")
        self.sb.run_cmd([ide_bin, "state", "quota", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        wpark_quota = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")
        self.sb.run_cmd([ide_bin, "state", "done", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        wpark_done = self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ed"], "#{E:window-status-current-format}")
        self.assertEqual(
            len({strip_tags(x) for x in (wpark_neutral, wpark_running, wpark_quota, wpark_done, wpark_approval)}),
            1,
        )
        self.assertIn("fg=#586E75,bg=#073642,nobold]󰚩 codex [Alt+A]", wpark_neutral)
        self.assertIn("fg=#2AA198,bg=#073642,nobold]󰚩 codex [Alt+A]", wpark_running)
        self.assertIn("fg=#B58900,bg=#073642,nobold]󰚩 codex [Alt+A]", wpark_quota)
        self.assertIn("fg=#859900,bg=#073642,nobold]󰚩 codex [Alt+A]", wpark_done)
        self.assertIn("fg=#CB4B16,bg=#073642,nobold]󰚩 codex [Alt+A]", wpark_approval)
        self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ed"]), check=True)
        self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
        self.sb.run_cmd([ide_bin, "state", "approval", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)

        sleft_plain = strip_tags(self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:status-left}"))
        wcur_plain = strip_tags(self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:window-status-current-format}"))
        ed_col = len(sleft_plain) + wcur_plain.index("Editor") + 2
        sh_col = len(sleft_plain) + wcur_plain.index("Shell") + 2
        self.sb.run_cmd([ide_bin, "_internal", "status-click", str(sh_col), "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "term")
        self.sb.run_cmd([ide_bin, "_internal", "status-click", str(ed_col), "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["tm"]), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "editor")

    def test_02_foreground_vs_background_done_fifo_and_parked_preservation(self) -> None:
        ide_bin = self.sb.ide_bin
        self.sb.tmux("select-pane", "-t", self.ws_alpha["ai"], check=True)
        drain_pty(self.client_mfd)
        self.sb.run_cmd([ide_bin, "state", "done", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "done")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn"), "0")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn_ts"), "")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "beta-ws")
        self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
        drain_pty(self.client_mfd)
        wcur_alpha_fg_done = self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:window-status-current-format}")
        self.assertIn("fg=#839496,bg=#073642,nobold]󰚩 claude (Alt+a)", wcur_alpha_fg_done)
        list_fg_done = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True).stdout
        self.assertTrue(any("alpha-ws" in ln and "DONE" in ln for ln in list_fg_done.splitlines()))
        self.sb.run_cmd([ide_bin, "state", "idle", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        list_idle = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True).stdout
        self.assertTrue(any("alpha-ws" in ln and "IDLE" in ln for ln in list_idle.splitlines()))

        time.sleep(0.03)
        self.sb.run_cmd([ide_bin, "state", "done", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_state"), "done")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_attn"), "1")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "beta-ws +1")
        sright_attn = self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:status-right}")
        self.assertIn("range=user|attn]#[fg=#CB4B16,bg=#073642,nobold]󰂚 beta-ws +1 ", sright_attn)

        fifo_plain = self.sb.run_cmd([ide_bin, "list", "--plain"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True).stdout.splitlines()
        self.assertEqual(fifo_plain, ["beta-ws", "gamma-ws", "alpha-ws"])

        list_mixed_plain = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True).stdout.splitlines()
        self.assertTrue(any(ln.lstrip().startswith("! ") and "beta-ws" in ln and "ATTN" in ln for ln in list_mixed_plain))
        self.assertTrue(any(ln.lstrip().startswith("! ") and "gamma-ws" in ln and "DONE" in ln for ln in list_mixed_plain))

        color_env = {k: v for k, v in self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]).items() if k != "NO_COLOR"}
        slines_ansi = self.sb.run_cmd([ide_bin, "_internal", "sessions-lines", "alpha-ws"], env=color_env, check=True).stdout.splitlines()
        beta_ansi = next(ln for ln in slines_ansi if ln.startswith("beta-ws\t"))
        gamma_ansi = next(ln for ln in slines_ansi if ln.startswith("gamma-ws\t"))
        self.assertIn("\x1b[38;2;203;75;22m󰂚\x1b[0m", beta_ansi)
        self.assertIn("\x1b[38;2;203;75;22mbeta-ws", beta_ansi)
        self.assertIn("\x1b[38;2;133;153;0m󰂚\x1b[0m", gamma_ansi)
        self.assertIn("\x1b[38;2;133;153;0mgamma-ws", gamma_ansi)
        self.assertIn("\x1b[38;2;133;153;0mDONE", gamma_ansi)

        l_mfd, l_sfd = pty.openpty()
        l_chunks: list[bytes] = []
        try:
            l_proc = subprocess.Popen([ide_bin, "list"], stdin=subprocess.DEVNULL, stdout=l_sfd, stderr=l_sfd, env=color_env)
            os.close(l_sfd)
            while True:
                try:
                    chunk = os.read(l_mfd, 16384)
                    if not chunk:
                        break
                    l_chunks.append(chunk)
                except OSError:
                    break
            self.assertEqual(l_proc.wait(timeout=5.0), 0)
        finally:
            try:
                os.close(l_mfd)
            except OSError:
                pass
        list_mixed_ansi = b"".join(l_chunks).decode("utf-8", "replace").splitlines()
        beta_list_ansi = next(ln for ln in list_mixed_ansi if "beta-ws" in ln)
        gamma_list_ansi = next(ln for ln in list_mixed_ansi if "gamma-ws" in ln)
        self.assertIn("\x1b[38;2;203;75;22m󰂚\x1b[0m", beta_list_ansi)
        self.assertIn("\x1b[38;2;203;75;22mbeta-ws", beta_list_ansi)
        self.assertIn("\x1b[38;2;133;153;0m󰂚\x1b[0m", gamma_list_ansi)
        self.assertIn("\x1b[38;2;133;153;0mgamma-ws", gamma_list_ansi)

        self.sb.run_cmd([ide_bin, "next", "alpha-ws"], env={**self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), "IDE_CLIENT": self.client_name}, check=True)
        drain_pty(self.client_mfd)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "beta-ws")
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=beta-ws:", "#{@ide_role}"), "ai")
        self.assertIn(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), ("", "0"))
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "gamma-ws")

        os.write(self.client_mfd, b"\x1bW")
        self.assertTrue(wait_until(lambda: (drain_pty(self.client_mfd) or self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "gamma-ws")))
        self.assertTrue(wait_until(lambda: (drain_pty(self.client_mfd) or self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary") == "")))
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=gamma-ws:", "#{@ide_role}"), "ai")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_state"), "idle")
        self.assertIn(self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_attn"), ("", "0"))

        self.sb.tmux("select-pane", "-t", self.ws_gamma["ed"], check=True)
        drain_pty(self.client_mfd)
        self.sb.run_cmd([ide_bin, "state", "done", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_attn"), "1")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "gamma-ws")
        self.sb.run_cmd([ide_bin, "next", "gamma-ws"], env={**self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), "IDE_CLIENT": self.client_name}, check=True)
        drain_pty(self.client_mfd)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=gamma-ws:", "#{@ide_role}"), "ai")
        self.assertIn(self.sb.tmux_out("show-options", "-qv", "-t", "=gamma-ws:", "@ide_ai_attn"), ("", "0"))
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "")

        self.sb.run_cmd([ide_bin, "next", "gamma-ws"], env={**self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), "IDE_CLIENT": self.client_name}, check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "gamma-ws")

        self.sb.run_cmd([ide_bin, "state", "done", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), "1")
        na_mfd, na_sfd = pty.openpty()
        try:
            na_env = {**self.sb.base_env, "TMUX": "", "TMUX_PANE": "", "IDE_CLIENT": "", "IDE_NO_ATTACH": "0"}
            na_res = subprocess.run([ide_bin, "next"], stdin=na_sfd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=na_env, text=True, check=False)
            self.assertEqual(na_res.returncode, 0)
        finally:
            os.close(na_sfd)
            os.close(na_mfd)
        self.assertIn(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), ("", "0"))

        self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
        self.sb.run_cmd([ide_bin, "state", "running", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_parked"), "1")
        list_parked_run = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True).stdout
        self.assertTrue(any("beta-ws" in ln and "WORKING" in ln for ln in list_parked_run.splitlines()))
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_active"), "1")
        self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ed"]), check=True)

    def test_03_stale_hook_shell_guard_and_exec_childless_ai(self) -> None:
        ide_bin = self.sb.ide_bin
        self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
        self.sb.run_cmd([ide_bin, "state", "approval", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "beta-ws")
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_beta["ai"], "-c", self.ws_beta["dir"], "exec /bin/sh", check=True)
        self.assertTrue(
            wait_until(
                lambda: any("beta-ws" in ln and "SHELL" in ln for ln in self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True).stdout.splitlines()),
                timeout=3.0,
            )
        )
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_state"), "")
        self.assertIn(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), ("", "0"))
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_active"), "0")

        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_beta["ai"], "-c", self.ws_beta["dir"], "exec sleep 300", check=True)
        self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ai"], "#{pane_current_command}") == "sleep"))
        self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
        self.sb.run_cmd([ide_bin, "state", "approval", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), "1")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "beta-ws")

    def test_04_sgr_status_bar_mouse_clicks(self) -> None:
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
        self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
        self.sb.tmux("set-environment", "-t", "=alpha-ws", "SSH_CONNECTION", "10.0.0.1 12345 10.0.0.2 22", check=True)
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self._read_pty_chunk(0.35)

        c_width = int(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{client_width}"))
        sr_raw = subprocess.run(
            ["tmux", "-u", "display-message", "-t", "=alpha-ws:", "-p", "#{T:status-right}"],
            env=self.sb.base_env,
            text=True,
            capture_output=True,
            check=True,
        ).stdout.rstrip("\n")
        sr_vis = re.sub(r"#\[[^\]]*\]", "", sr_raw)

        def sr_col(label: str) -> int:
            pos = sr_vis.index(label)
            return c_width - _cell_w(sr_vis[pos:]) + 1

        ssh_x = sr_col("󰣀")
        os.write(self.client_mfd, f"\x1b[<0;{ssh_x};1M\x1b[<0;{ssh_x};1m".encode())
        ssh_out = ANSI_STRIP_RE.sub("", self._read_pty_chunk(0.35).decode("utf-8", "replace"))
        self.assertNotIn("IDE Workspace & Editor Keybindings", ssh_out)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "alpha-ws")
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "editor")

        sl_vis = re.sub(
            r"#\[[^\]]*\]",
            "",
            subprocess.run(["tmux", "-u", "display-message", "-t", "=alpha-ws:", "-p", "#{T:status-left}"], env=self.sb.base_env, text=True, capture_output=True, check=True).stdout.rstrip("\n"),
        )
        wc_vis = re.sub(
            r"#\[[^\]]*\]",
            "",
            subprocess.run(["tmux", "-u", "display-message", "-t", "=alpha-ws:", "-p", "#{T:window-status-current-format}"], env=self.sb.base_env, text=True, capture_output=True, check=True).stdout.rstrip("\n"),
        )
        empty_mid_x = _cell_w(sl_vis) + _cell_w(wc_vis) + 6
        self._read_pty_chunk(0.35)
        os.write(self.client_mfd, f"\x1b[<0;{empty_mid_x};1M\x1b[<0;{empty_mid_x};1m".encode())
        self._read_pty_chunk(0.35)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "editor")
        self.sb.tmux("resize-pane", "-Z", "-t", self.ws_alpha["ed"], check=True)
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self._read_pty_chunk(0.2)
        os.write(self.client_mfd, f"\x1b[<0;{empty_mid_x + 18};1M\x1b[<0;{empty_mid_x + 18};1m".encode())
        self._read_pty_chunk(0.35)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{window_zoomed_flag}"), "1")

        wc_zoom_vis = re.sub(
            r"#\[[^\]]*\]",
            "",
            subprocess.run(["tmux", "-u", "display-message", "-t", "=alpha-ws:", "-p", "#{T:window-status-current-format}"], env=self.sb.base_env, text=True, capture_output=True, check=True).stdout.rstrip("\n"),
        )
        zoom_tab_x = _cell_w(sl_vis) + _cell_w(wc_zoom_vis[: wc_zoom_vis.index("ZOOM")]) + 1
        os.write(self.client_mfd, f"\x1b[<0;{zoom_tab_x};1M\x1b[<0;{zoom_tab_x};1m".encode())
        self.assertTrue(wait_until(lambda: (self._pump_pty(0.03) or self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{window_zoomed_flag}") == "0")))
        self.sb.tmux("resize-pane", "-Z", "-t", self.ws_alpha["ed"], check=True)
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self.assertIn("ZOOM", self._wait_pty_text("ZOOM", timeout=2.0))
        os.write(self.client_mfd, f"\x1b[<0;{zoom_tab_x};1M\x1b[<0;{zoom_tab_x};1m".encode())
        self.assertTrue(wait_until(lambda: (self._pump_pty(0.03) or self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{window_zoomed_flag}") == "0")))
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self._read_pty_chunk(0.35)

        term_tab_x = _cell_w(sl_vis) + _cell_w(wc_vis[: wc_vis.index("Shell")]) + 1
        os.write(self.client_mfd, f"\x1b[<0;{term_tab_x};1M\x1b[<0;{term_tab_x};1m".encode())
        self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}") == "term")))
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self._read_pty_chunk(0.35)

        ai_tab_x = _cell_w(sl_vis) + 3
        os.write(self.client_mfd, f"\x1b[<0;{ai_tab_x};1M\x1b[<0;{ai_tab_x};1m".encode())
        self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}") == "ai")))
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self._read_pty_chunk(0.35)

        wc_ai_vis = re.sub(
            r"#\[[^\]]*\]",
            "",
            subprocess.run(["tmux", "-u", "display-message", "-t", "=alpha-ws:", "-p", "#{T:window-status-current-format}"], env=self.sb.base_env, text=True, capture_output=True, check=True).stdout.rstrip("\n"),
        )
        ed_tab_x = _cell_w(sl_vis) + _cell_w(wc_ai_vis[: wc_ai_vis.index("Editor")]) + 1
        os.write(self.client_mfd, f"\x1b[<0;{ed_tab_x};1M\x1b[<0;{ed_tab_x};1m".encode())
        self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}") == "editor")))
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self._read_pty_chunk(0.35)

        help_x = sr_col("Help")
        os.write(self.client_mfd, f"\x1b[<0;{help_x};1M\x1b[<0;{help_x};1m".encode())
        help_out = self._wait_pty_text("IDE Workspace & Editor Keybindings", timeout=4.0)
        self.assertIn("IDE Workspace & Editor Keybindings", help_out)
        os.write(self.client_mfd, b"q")
        self._read_pty_chunk(1.2)
        self.sb.tmux("set-environment", "-u", "-t", "=alpha-ws", "SSH_CONNECTION", check=True)
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self._read_pty_chunk(0.25)

        attn_x = sr_col("beta-ws")
        os.write(self.client_mfd, f"\x1b[<0;{attn_x};1M\x1b[<0;{attn_x};1m".encode())
        self.assertTrue(wait_until(lambda: (self._pump_pty(0.08) or self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "beta-ws")))
        self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary") == "")))

        mock_fzf = os.path.join(self.sb.root, "mock-fzf-8h.py")
        with open(mock_fzf, "w", encoding="utf-8") as fh:
            fh.write(
                "#!/usr/bin/env python3\n"
                "import os, sys\n"
                "lines = [l.rstrip('\\n') for l in sys.stdin if l.strip()]\n"
                "target = os.environ.get('MOCK_FZF_TARGET', '')\n"
                "key = os.environ.get('MOCK_FZF_KEY', '')\n"
                "picked = next((l for l in lines if l.split('\\t', 1)[0] == target), lines[0])\n"
                "print(key)\n"
                "print(picked)\n"
            )
        os.chmod(mock_fzf, 0o755)
        self.sb.tmux("set-environment", "-g", "IDE_FZF_BIN", mock_fzf, check=True)
        self.sb.tmux("set-environment", "-g", "MOCK_FZF_KEY", "", check=True)
        self.sb.tmux("set-environment", "-g", "MOCK_FZF_TARGET", "alpha-ws", check=True)
        self.sb.tmux("refresh-client", "-t", self.client_name, "-S", check=True)
        self._wait_pty_text("(Alt+w)", timeout=2.0)
        self._read_pty_chunk(0.15)
        sr_raw2 = subprocess.run(
            ["tmux", "-u", "display-message", "-t", "=beta-ws:", "-p", "#{T:status-right}"],
            env=self.sb.base_env,
            text=True,
            capture_output=True,
            check=True,
        ).stdout.rstrip("\n")
        sr_vis2 = re.sub(r"#\[[^\]]*\]", "", sr_raw2)
        fleet_x = c_width - _cell_w(sr_vis2[sr_vis2.index("(Alt+w)") :]) + 1
        os.write(self.client_mfd, f"\x1b[<0;{fleet_x};1M\x1b[<0;{fleet_x};1m".encode())
        self.assertTrue(wait_until(lambda: (self._pump_pty(0.1) or self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "alpha-ws"), timeout=4.0))
        self._read_pty_chunk(0.2)

    def test_05_zero_fork_hook_guards_and_refresh(self) -> None:
        ide_bin = self.sb.ide_bin
        for s_clean in ("alpha-ws", "beta-ws", "gamma-ws"):
            self.sb.run_cmd([ide_bin, "state", "idle", s_clean], env=self.sb.sess_env(s_clean), check=True)
        self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
        self._read_pty_chunk(0.25)

        real_ide_path = os.path.realpath(ide_bin)
        ack_hook_log = os.path.join(self.sb.root, "ack_hook.log")
        with open(ack_hook_log, "w", encoding="utf-8"): pass
        os.unlink(ide_bin)
        with open(ide_bin, "w", encoding="utf-8") as wf:
            wf.write(
                "#!/usr/bin/env python3\n"
                "import os, sys\n"
                f"log_p = {ack_hook_log!r}\n"
                f"real_p = {real_ide_path!r}\n"
                "if sys.argv[1:3] == ['_internal', 'ack-hook']:\n"
                "    with open(log_p, 'a', encoding='utf-8') as lf:\n"
                "        lf.write(' '.join(sys.argv[1:]) + '\\n')\n"
                "os.execv(real_p, [real_p, *sys.argv[1:]])\n"
            )
        os.chmod(ide_bin, 0o755)
        try:
            self.sb.tmux("select-pane", "-t", self.ws_alpha["tm"], check=True)
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
            os.write(self.client_mfd, b"\x1bt")
            self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}") == "term")))
            os.write(self.client_mfd, b"\x1bk")
            self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}") == "editor")))
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ai"], check=True)
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
            self.sb.tmux("set-option", "-q", "-u", "-t", "=alpha-ws:", "@ide_ai_state", check=True)
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ai"], check=True)
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=plain-non-ide", check=True)
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)

            self.sb.run_cmd([ide_bin, "state", "done", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn"), "1")
            self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "alpha-ws")
            self.sb.tmux("select-pane", "-t", self.ws_alpha["tm"], check=True)
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
            self._read_pty_chunk(0.3)
            self.assertEqual(read_text(ack_hook_log), "")

            self.sb.tmux("select-pane", "-t", self.ws_alpha["ai"], check=True)
            self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or "_internal ack-hook alpha-ws" in read_text(ack_hook_log))))
            self.assertTrue(
                wait_until(
                    lambda: (
                        self._pump_pty(0.05)
                        or (
                            self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn") in ("", "0")
                            and self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary") == ""
                        )
                    )
                )
            )
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "idle")

            self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
            self._read_pty_chunk(0.15)
            with open(ack_hook_log, "w", encoding="utf-8"): pass
            self.sb.run_cmd([ide_bin, "state", "approval", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn"), "1")
            self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "alpha-ws")
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ai"], check=True)
            self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or "_internal ack-hook alpha-ws" in read_text(ack_hook_log))))
            self.assertTrue(
                wait_until(
                    lambda: (
                        self._pump_pty(0.05)
                        or (
                            self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn") in ("", "0")
                            and self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary") == ""
                        )
                    )
                )
            )
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "approval")
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
            self._read_pty_chunk(0.15)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "approval")
            self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "")
            wcur_ack_app = self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:window-status-current-format}")
            self.assertIn("fg=#CB4B16,bg=#073642,nobold]󰚩 claude (Alt+a)", wcur_ack_app)

            self.sb.tmux("select-pane", "-t", self.ws_alpha["ai"], check=True)
            self._read_pty_chunk(0.15)
            self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
            self.sb.run_cmd([ide_bin, "state", "approval", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "approval")
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn"), "0")
            self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "")
            self.sb.run_cmd([ide_bin, "state", "idle", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)

            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=beta-ws", check=True)
            self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
            self._read_pty_chunk(0.15)
            self.sb.run_cmd([ide_bin, "state", "running", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
            with open(ack_hook_log, "w", encoding="utf-8"): pass
            self.sb.tmux("select-pane", "-t", self.ws_beta["ai"], check=True)
            self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
            self.sb.run_cmd([ide_bin, "state", "quota", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
            self.sb.tmux("select-pane", "-t", self.ws_beta["ai"], check=True)
            self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
            self._read_pty_chunk(0.25)
            self.assertEqual(read_text(ack_hook_log), "")
            self.sb.run_cmd([ide_bin, "state", "idle", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)

            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
            self._read_pty_chunk(0.15)
            self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ai"], check=True)
            self._read_pty_chunk(0.2)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "running")
            self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
            self.sb.run_cmd([ide_bin, "state", "idle", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)

            self.sb.tmux("select-pane", "-t", self.ws_beta["ai"], check=True)
            self._read_pty_chunk(0.15)
            with open(ack_hook_log, "w", encoding="utf-8"): pass
            self.sb.run_cmd([ide_bin, "state", "approval", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), "1")
            self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "beta-ws")
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=beta-ws", check=True)
            self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or "_internal ack-hook beta-ws" in read_text(ack_hook_log))))
            self.assertTrue(
                wait_until(
                    lambda: (
                        self._pump_pty(0.05)
                        or (
                            self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn") in ("", "0")
                            and self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary") == ""
                        )
                    )
                )
            )
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_state"), "approval")

            self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
            self._read_pty_chunk(0.15)
            with open(ack_hook_log, "w", encoding="utf-8"): pass
            self.sb.run_cmd([ide_bin, "state", "running", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_active"), "1")
            self.sb.tmux("respawn-pane", "-k", "-t", self.ws_beta["ai"], "-c", self.ws_beta["dir"], "exec /bin/sh", check=True)
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ai"], "#{pane_current_command}") == "sh"))
            self.sb.tmux("select-pane", "-t", self.ws_beta["ai"], check=True)
            self.assertTrue(wait_until(lambda: (self._pump_pty(0.05) or "_internal ack-hook beta-ws" in read_text(ack_hook_log))))
            self.assertTrue(
                wait_until(
                    lambda: (
                        self._pump_pty(0.05)
                        or (
                            self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_state") == ""
                            and self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_active") == "0"
                        )
                    )
                )
            )

            self.sb.tmux("respawn-pane", "-k", "-t", self.ws_beta["ai"], "-c", self.ws_beta["dir"], "exec sleep 300", check=True)
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ai"], "#{pane_current_command}") == "sleep"))
            self.sb.tmux("select-pane", "-t", self.ws_beta["ai"], check=True)
            self.sb.run_cmd([ide_bin, "state", "running", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
            self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_active"), "1")
            self.sb.tmux("respawn-pane", "-k", "-t", self.ws_beta["ai"], "-c", self.ws_beta["dir"], "exec /bin/sh", check=True)
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ai"], "#{pane_current_command}") == "sh"))
            self.sb.run_cmd([ide_bin, "_internal", "toggle", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=beta-ws:", "#{@ide_role}"), "editor")
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_state"), "")
            self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_fleet_active"), "0")
        finally:
            try:
                os.unlink(ide_bin)
            except FileNotFoundError:
                pass
            os.symlink(real_ide_path, ide_bin)

        # (8j) ide refresh
        r_ref_bad = self.sb.run_cmd([ide_bin, "refresh", "no-such-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=False)
        self.assertNotEqual(r_ref_bad.returncode, 0)
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_alpha["tm"], "-c", self.ws_alpha["dir"], "env PS1='PROMPT> ' bash --norc --noprofile -i", check=True)
        self.assertTrue(wait_until(lambda: "PROMPT>" in self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_alpha["tm"])))
        self.sb.tmux("send-keys", "-t", self.ws_alpha["tm"], "-l", "git commit -m 'unsent draft", check=True)
        self.assertTrue(wait_until(lambda: "git commit -m 'unsent draft" in self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_alpha["tm"])))
        alpha_sock = self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_socket")
        has_nvim = shutil.which("nvim") is not None
        if has_nvim:
            stale_ed_sub = os.path.join(self.ws_alpha["dir"], "stale_ed")
            os.makedirs(stale_ed_sub, exist_ok=True)
            self.sb.tmux(
                "respawn-pane",
                "-k",
                "-t",
                self.ws_alpha["ed"],
                "-c",
                stale_ed_sub,
                f"exec nvim --headless -u NONE -i NONE --listen {shlex.quote(alpha_sock)} -c \"lua _G.apply_home_settings_theme = function() vim.g.hs_theme_reloaded = (vim.g.hs_theme_reloaded or 0) + 1 end\"",
                check=True,
            )
            self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(alpha_sock, "exists('*v:lua.apply_home_settings_theme')", "1")))
            shutil.rmtree(stale_ed_sub)
        r_ref_all = self.sb.run_cmd([ide_bin, "refresh"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.assertIn("Refreshed 3 IDE session(s)", r_ref_all.stdout)
        self.assertNotIn("shell", r_ref_all.stdout)
        time.sleep(0.15)
        tm_cap_after = self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_alpha["tm"])
        self.assertIn("git commit -m 'unsent draft", tm_cap_after)
        self.assertNotIn("_hs_recover_stale_cwd", tm_cap_after)
        if has_nvim:
            ed_cwd_after = subprocess.run(
                ["nvim", "--headless", "--server", alpha_sock, "--remote-expr", "luaeval('(vim.uv or vim.loop).cwd() or \"\"')"],
                env=self.sb.base_env,
                stdin=subprocess.DEVNULL,
                text=True,
                capture_output=True,
                timeout=3,
                check=True,
            ).stdout.strip()
            ed_wrapped = subprocess.run(
                ["nvim", "--headless", "--server", alpha_sock, "--remote-expr", "luaeval('tostring(vim.fs and vim.fs._hs_abspath_wrapped == true)')"],
                env=self.sb.base_env,
                stdin=subprocess.DEVNULL,
                text=True,
                capture_output=True,
                timeout=3,
                check=True,
            ).stdout.strip()
            ed_theme_cnt = subprocess.run(
                ["nvim", "--headless", "--server", alpha_sock, "--remote-expr", "luaeval('tostring(vim.g.hs_theme_reloaded or 0)')"],
                env=self.sb.base_env,
                stdin=subprocess.DEVNULL,
                text=True,
                capture_output=True,
                timeout=3,
                check=True,
            ).stdout.strip()
            sub_dir = os.path.join(self.ws_alpha["dir"], "sub")
            self.assertIn(os.path.realpath(ed_cwd_after), (os.path.realpath(self.ws_alpha["dir"]), os.path.realpath(sub_dir)))
            self.assertEqual(ed_wrapped, "true")
            self.assertEqual(ed_theme_cnt, "1")

    def test_06_five_tier_urgency_and_multi_ack(self) -> None:
        ide_bin = self.sb.ide_bin
        ws_delta = self.sb.make_ws("delta-ws", ai_cmd="sleep 300", ai_cli="claude", git_branch="feat/cache", in_home=True)
        ws_shell = self.sb.make_ws("shell-ws", ai_cmd="exec /bin/sh", ai_cli="agy", git_branch="", in_home=False)
        for s_restore, ws_obj in (("alpha-ws", self.ws_alpha), ("beta-ws", self.ws_beta), ("gamma-ws", self.ws_gamma)):
            self.sb.tmux("respawn-pane", "-k", "-t", ws_obj["ai"], "-c", ws_obj["dir"], "exec sleep 300", check=True)
            self.sb.tmux("set-option", "-q", "-t", f"={s_restore}:", "@ide_workdir", ws_obj["dir"], check=True)
        self.assertTrue(
            wait_until(
                lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ai"], "#{pane_current_command}") == "sleep"
                and self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ai"], "#{pane_current_command}") == "sleep"
                and self.sb.tmux_out("display-message", "-p", "-t", self.ws_gamma["ai"], "#{pane_current_command}") == "sleep"
                and self.sb.tmux_out("display-message", "-p", "-t", ws_shell["ai"], "#{pane_current_command}") == "sh"
            )
        )
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
        self.sb.tmux("select-pane", "-t", self.ws_gamma["ed"], check=True)
        self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
        self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
        self.sb.tmux("select-pane", "-t", ws_delta["ed"], check=True)
        self._read_pty_chunk(0.15)

        self.sb.run_cmd([ide_bin, "state", "done", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        time.sleep(0.03)
        self.sb.run_cmd([ide_bin, "state", "approval", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.sb.run_cmd([ide_bin, "state", "running", "delta-ws"], env=self.sb.sess_env("delta-ws", ws_delta["ai"]), check=True)
        self.sb.run_cmd([ide_bin, "state", "idle", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True)

        now_epoch = int(time.time())
        self.sb.tmux("set-option", "-q", "-t", "=alpha-ws:", "@ide_ai_state_ts", str(now_epoch - 1560), check=True)
        self.sb.tmux("set-option", "-q", "-t", "=beta-ws:", "@ide_ai_state_ts", str(now_epoch - 180), check=True)
        self.sb.tmux("set-option", "-q", "-t", "=delta-ws:", "@ide_ai_state_ts", str(now_epoch - 480), check=True)
        self.sb.tmux("set-option", "-q", "-t", "=gamma-ws:", "@ide_ai_state_ts", str(now_epoch - 120), check=True)

        self.sb.run_cmd([ide_bin, "state", "running", "delta-ws"], env=self.sb.sess_env("delta-ws", ws_delta["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=delta-ws:", "@ide_ai_state_ts"), str(now_epoch - 480))

        tier_order = self.sb.run_cmd([ide_bin, "list", "--plain"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout.splitlines()
        self.assertEqual(tier_order, ["alpha-ws", "beta-ws", "delta-ws", "gamma-ws", "shell-ws"])
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "alpha-ws +1")

        tier_table = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout.splitlines()
        self.assertTrue(any("alpha-ws" in ln and "ATTN 26m" in ln for ln in tier_table))
        self.assertTrue(any("beta-ws" in ln and "DONE 3m" in ln for ln in tier_table))
        self.assertTrue(any("delta-ws" in ln and "WORKING 8m" in ln for ln in tier_table))
        self.assertTrue(any("gamma-ws" in ln and "IDLE 2m" in ln for ln in tier_table))
        self.assertTrue(any("shell-ws" in ln and "SHELL" in ln and "SHELL " not in ln.split("SHELL", 1)[1][:2] for ln in tier_table))
        ws_col_idx = tier_table[0].index("WORKSPACE")
        for row_ln in tier_table[1:]:
            self.assertIn(row_ln[ws_col_idx : ws_col_idx + 1], ("~", "/"))

        prev_alpha_age = self.sb.run_cmd([ide_bin, "_internal", "session-preview", "alpha-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        self.assertIn("ATTN 26m", prev_alpha_age)

        self.sb.run_cmd([ide_bin, "next", "gamma-ws"], env={**self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), "IDE_CLIENT": self.client_name}, check=True)
        self._read_pty_chunk(0.15)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "alpha-ws")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "beta-ws")

        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
        self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
        self._read_pty_chunk(0.15)
        self.sb.run_cmd([ide_bin, "state", "approval", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "alpha-ws +1")
        self.sb.run_cmd([ide_bin, "ack", "alpha-ws", "beta-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_state"), "idle")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn"), "0")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "approval")
        muted_list = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout.splitlines()
        self.assertTrue(any("alpha-ws" in ln and "ATTN" in ln and not ln.lstrip().startswith("!") for ln in muted_list))

    def test_07_os_focus_notifications_and_chunked_idle_prompt(self) -> None:
        ide_bin = self.sb.ide_bin
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
        self.sb.tmux("select-pane", "-t", self.ws_alpha["ai"], check=True)
        self.assertTrue(wait_until(lambda: (drain_pty(self.client_mfd) or "focused" in self.sb.tmux_out("list-clients", "-t", "=alpha-ws", "-F", "#{client_flags}"))))
        self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)

        with open(self.rules_file, "w", encoding="utf-8") as rf:
            rf.write(
                f'ide_notify() {{ printf "%s|%s|%s|%s|%s|%s\\n" "$1" "$2" "$3" "$4" "$5" "$6" >> {shlex.quote(self.notify_hook_log)}; }}\n'
            )
        with open(self.mock_nsend, "w", encoding="utf-8") as nf:
            nf.write(
                "#!/usr/bin/env python3\n"
                "import sys\n"
                f"with open({self.os_notify_log!r}, 'a', encoding='utf-8') as f:\n"
                "    f.write('|'.join(sys.argv[1:]) + '\\n')\n"
            )
        os.chmod(self.mock_nsend, 0o755)
        notif_base_env = self._notif_base_env()

        os.write(self.client_mfd, b"\x1b[O")
        self.assertTrue(wait_until(lambda: (drain_pty(self.client_mfd) or "focused" not in self.sb.tmux_out("list-clients", "-t", "=alpha-ws", "-F", "#{client_flags}"))))

        codex_json = '{"type":"agent-turn-complete","last-assistant-message":"Checks <green> & fast"}'
        self.sb.run_cmd([ide_bin, "state", "done", codex_json], env={**notif_base_env, "IDE_NOTIFY": "1"}, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "done")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn"), "1")
        title_unfocused = self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{E:set-titles-string}")
        self.assertTrue(title_unfocused.startswith("[!] alpha-ws"))
        self.assertTrue(wait_until(lambda: os.path.isfile(self.notify_hook_log) and "done|alpha-ws|claude|" in read_text(self.notify_hook_log)))
        self.assertTrue(wait_until(lambda: os.path.isfile(self.os_notify_log) and "Checks &lt;green&gt; &amp; fast" in read_text(self.os_notify_log)))
        self.assertIn("string:x-canonical-private-synchronous:ide-alpha-ws", read_text(self.os_notify_log))

        def pipe_chunked_hook(chunks: list[bytes], delay_s: float = 0.0) -> None:
            proc = subprocess.Popen(
                [ide_bin, "state", "approval", "alpha-ws"],
                stdin=subprocess.PIPE,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                env={**notif_base_env, "IDE_NOTIFY": "1"},
            )
            assert proc.stdin is not None
            for idx_c, ch_bytes in enumerate(chunks):
                if idx_c > 0 and delay_s > 0:
                    time.sleep(delay_s)
                proc.stdin.write(ch_bytes)
                proc.stdin.flush()
            proc.stdin.close()
            rc_p = proc.wait(timeout=5.0)
            self.assertEqual(rc_p, 0)

        chunk_a = ('{"pad":"' + ("x" * 110000)).encode("utf-8")
        chunk_b = (("y" * 290000) + '","notification_type":"idle_prompt","message":"Slow writer 400KB"}').encode("utf-8")
        pipe_chunked_hook([chunk_a, chunk_b], delay_s=0.015)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "done")

        oversized_idle = ('{"notification_type":"idle_prompt","pad":"' + ("z" * 1300000) + '"}').encode("utf-8")
        pipe_chunked_hook([oversized_idle[:600000], oversized_idle[600000:]], delay_s=0.005)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "done")

        os.write(self.client_mfd, b"\x1b[I")
        self.assertTrue(
            wait_until(
                lambda: (
                    drain_pty(self.client_mfd)
                    or (
                        self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn") == "0"
                        and self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state") == "idle"
                    )
                )
            )
        )

        self.sb.tmux("select-pane", "-t", self.ws_alpha["ed"], check=True)
        drain_pty(self.client_mfd)
        with open(self.os_notify_log, "w", encoding="utf-8"): pass
        with open(self.notify_hook_log, "w", encoding="utf-8"): pass
        self.sb.run_cmd([ide_bin, "state", "done", "--message", "Visible pane done", "alpha-ws"], env={**notif_base_env, "IDE_NOTIFY": "1"}, check=True)
        self.assertTrue(wait_until(lambda: os.path.isfile(self.notify_hook_log) and "Visible pane done" in read_text(self.notify_hook_log)))
        time.sleep(0.1)
        self.assertEqual(read_text(self.os_notify_log), "")

        with open(self.notify_hook_log, "w", encoding="utf-8"): pass
        self.sb.run_cmd([ide_bin, "state", "done", "--message", "Duplicate", "alpha-ws"], env={**notif_base_env, "IDE_NOTIFY": "always"}, check=True)
        time.sleep(0.15)
        self.assertEqual(read_text(self.notify_hook_log), "")

        self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Always banner", "alpha-ws"], env={**notif_base_env, "IDE_NOTIFY": "always"}, check=True)
        self.assertTrue(wait_until(lambda: "Always banner" in read_text(self.os_notify_log)))

        self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=notif_base_env, check=True)
        with open(self.os_notify_log, "w", encoding="utf-8"): pass
        self.sb.tmux("resize-pane", "-Z", "-t", self.ws_alpha["ed"], check=True)
        self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Zoomed editor blocker", "alpha-ws"], env={**notif_base_env, "IDE_NOTIFY": "1"}, check=True)
        self.assertTrue(wait_until(lambda: "Zoomed editor blocker" in read_text(self.os_notify_log)))
        self.sb.tmux("resize-pane", "-Z", "-t", self.ws_alpha["ed"], check=True)

        self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=notif_base_env, check=True)
        with open(self.os_notify_log, "w", encoding="utf-8"): pass
        self.sb.run_cmd(
            [ide_bin, "state", "approval", "--message", "SSH blocker", "alpha-ws"],
            env={**notif_base_env, "IDE_NOTIFY": "always", "SSH_CONNECTION": "10.0.0.1 1234 10.0.0.2 22"},
            check=True,
        )
        time.sleep(0.15)
        self.assertEqual(read_text(self.os_notify_log), "")

        self.sb.tmux("set-environment", "-g", "IDE_NOTIFY", "always", check=True)
        self.sb.tmux("set-environment", "-t", "=alpha-ws", "-r", "IDE_NOTIFY", check=True)
        env_no_notify_var = {k: v for k, v in notif_base_env.items() if k != "IDE_NOTIFY"}
        self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=env_no_notify_var, check=True)
        with open(self.os_notify_log, "w", encoding="utf-8"): pass
        self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Session muted -r", "alpha-ws"], env=env_no_notify_var, check=True)
        time.sleep(0.15)
        self.assertEqual(read_text(self.os_notify_log), "")
        self.sb.tmux("set-environment", "-t", "=alpha-ws", "IDE_NOTIFY", "", check=True)
        self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=env_no_notify_var, check=True)
        self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Session muted empty", "alpha-ws"], env=env_no_notify_var, check=True)
        time.sleep(0.15)
        self.assertEqual(read_text(self.os_notify_log), "")
        self.sb.tmux("set-environment", "-gu", "IDE_NOTIFY", check=True)
        self.sb.tmux("set-environment", "-t", "=alpha-ws", "-u", "IDE_NOTIFY", check=True)

        self.sb.run_cmd([ide_bin, "state", "idle", "alpha-ws"], env=notif_base_env, check=True)
        self.sb.run_cmd([ide_bin, "state", "idle", "delta-ws"], env=self.sb.sess_env("delta-ws"), check=True)

    def test_08_pr_badges_vcs_hooks_git_config_and_worktree_guard(self) -> None:
        ide_bin = self.sb.ide_bin
        now_epoch = int(time.time())
        ws_delta_dir = os.path.join(self.sb.thome, "projects", "delta-ws")
        self.sb.run_cmd(["git", "-C", self.ws_alpha["dir"], "remote", "add", "origin", "git@github.com:acme/alpha-ws.git"], check=True)
        self.sb.run_cmd(["git", "-C", self.ws_alpha["dir"], "config", "branch.feat/switcher.pr", "42"], check=True)

        pr_cache_dir = os.path.join(self.sb.xdg_cache, "git-pr-prompt")
        os.makedirs(pr_cache_dir, exist_ok=True)
        delta_common = os.path.realpath(os.path.join(ws_delta_dir, ".git"))
        delta_key = re.sub(r"[^A-Za-z0-9._-]", "_", delta_common)
        with open(os.path.join(pr_cache_dir, f"{delta_key}.state"), "w", encoding="utf-8") as cf:
            cf.write(f"feat/cache|108|https://gitlab.example.com/team/delta/-/merge_requests/108|{now_epoch}\n")

        beta_common = os.path.realpath(os.path.join(self.ws_beta["dir"], ".git"))
        beta_key = re.sub(r"[^A-Za-z0-9._-]", "_", beta_common)
        self.sb.run_cmd(["git", "-C", self.ws_beta["dir"], "checkout", "-q", "-b", "feat/no-pr"], check=True)
        with open(os.path.join(pr_cache_dir, f"{beta_key}.state"), "w", encoding="utf-8") as cf:
            cf.write(f"feat/no-pr|NONE||{now_epoch}\n")

        pr_list = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        self.assertIn("feat/switcher@42*", pr_list)
        self.assertIn("feat/cache@108", pr_list)
        self.assertNotIn("feat/no-pr@", pr_list)
        self.assertIn("feat/no-pr", pr_list)

        with open(self.mock_browser, "w", encoding="utf-8") as bf:
            bf.write(f'#!/bin/sh\nprintf "%s\\n" "$1" >> {shlex.quote(self.browser_log)}\n')
        os.chmod(self.mock_browser, 0o755)
        self.sb.run_cmd([ide_bin, "pr", "alpha-ws"], env={**self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), "IDE_BROWSER": self.mock_browser}, check=True)
        self.assertTrue(wait_until(lambda: os.path.isfile(self.browser_log) and "https://github.com/acme/alpha-ws/pull/42" in read_text(self.browser_log)))

        self.sb.run_cmd(
            [ide_bin, "pr", "delta-ws"],
            env={**self.sb.sess_env("delta-ws"), "SSH_CONNECTION": "10.0.0.1 1 10.0.0.2 22"},
            check=True,
        )
        self.assertEqual(self.sb.tmux_out("show-buffer"), "https://gitlab.example.com/team/delta/-/merge_requests/108")
        self.assertNotEqual(self.sb.run_cmd([ide_bin, "pr", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ed"]), check=False).returncode, 0)

        vcs_inv_log = os.path.join(self.sb.root, "vcs_invocations.log")
        with open(self.rules_file, "a", encoding="utf-8") as rf:
            rf.write(
                f'ide_vcs_summary() {{ printf "%s\\n" "$1" >> {shlex.quote(vcs_inv_log)}; if [ "$1" = {shlex.quote(self.ws_gamma["dir"])} ]; then echo "rev/999|1|rev/999 (pending)|https://cr.example.com/999"; else sleep 2; fi; }}\n'
            )
        vcs_prev_gamma = self.sb.run_cmd([ide_bin, "_internal", "session-preview", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        prev_vcs_calls = [ln.strip() for ln in read_text(vcs_inv_log).splitlines() if ln.strip()] if os.path.isfile(vcs_inv_log) else []
        self.assertIn("rev/999 (pending)", vcs_prev_gamma)
        self.assertEqual(prev_vcs_calls, [self.ws_gamma["dir"]])
        with open(vcs_inv_log, "w", encoding="utf-8"): pass
        t0 = time.monotonic()
        vcs_hook_list = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        elapsed_vcs = time.monotonic() - t0
        list_vcs_calls = [ln.strip() for ln in read_text(vcs_inv_log).splitlines() if ln.strip()] if os.path.isfile(vcs_inv_log) else []
        self.assertIn("rev/999*", vcs_hook_list)
        self.assertEqual(len(list_vcs_calls), 5)
        self.assertLess(elapsed_vcs, 5.0)

        vcs_conc_dir = os.path.join(self.sb.root, "vcs_conc_markers")
        os.makedirs(vcs_conc_dir, exist_ok=True)
        with open(self.rules_file, "w", encoding="utf-8") as rf:
            rf.write(
                "ide_vcs_summary() {\n"
                f'  : > {shlex.quote(vcs_conc_dir)}/"$$"\n'
                "  i=0\n"
                '  while [ "$i" -lt 25 ]; do\n'
                f'    set -- {shlex.quote(vcs_conc_dir)}/*\n'
                '    if [ "$#" -ge 2 ]; then printf "par-ok|0|par-ok\\n"; return 0; fi\n'
                "    sleep 0.01\n"
                "    i=$((i + 1))\n"
                "  done\n"
                '  printf "serial-fail|0|serial-fail\\n"\n'
                "}\n"
            )
        par_lines_out = self.sb.run_cmd([ide_bin, "_internal", "sessions-lines", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        self.assertIn("par-ok", par_lines_out)
        self.assertNotIn("serial-fail", par_lines_out)
        shutil.rmtree(vcs_conc_dir, ignore_errors=True)

        with open(self.rules_file, "w", encoding="utf-8") as rf:
            rf.write(
                f'ide_notify() {{ printf "%s|%s|%s|%s|%s|%s\\n" "$1" "$2" "$3" "$4" "$5" "$6" >> {shlex.quote(self.notify_hook_log)}; }}\n'
            )

        inc_cfg = os.path.join(self.sb.root, "git-corp.inc")
        with open(inc_cfg, "w", encoding="utf-8") as icf:
            icf.write('[url "https://gitlab.corp.example/"]\n\tinsteadOf = corp:[git]:\n[remote "origin"]\n\tforge = gitlab\n')
        global_git_cfg = os.path.join(self.sb.root, "global.gitconfig")
        with open(global_git_cfg, "w", encoding="utf-8") as ggf:
            ggf.write(f'[includeIf "gitdir:{self.ws_gamma["dir"].rstrip("/")}/"]\n\tpath = "{inc_cfg}"\n')
        self.sb.run_cmd(["git", "-C", self.ws_gamma["dir"], "init", "-q", "-b", 'feat/wip]"1'], check=True)
        self.sb.run_cmd(["git", "-C", self.ws_gamma["dir"], "remote", "add", "origin", "corp:[git]:platform/gamma.git"], check=True)
        self.sb.run_cmd(["git", "-C", self.ws_gamma["dir"], "config", 'branch.feat/wip]"1.pr', "77"], check=True)
        self.sb.run_cmd(["git", "-C", self.ws_gamma["dir"], "config", 'branch.feat/wip]"1.prurl', "-aCalculator"], check=True)
        with open(self.browser_log, "w", encoding="utf-8"): pass
        gamma_env_git = {**self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), "GIT_CONFIG_GLOBAL": global_git_cfg, "IDE_BROWSER": self.mock_browser}
        gamma_pr_list = self.sb.run_cmd([ide_bin, "list"], env=gamma_env_git, check=True).stdout
        self.assertIn('feat/wip]"1@77', gamma_pr_list)
        self.sb.run_cmd([ide_bin, "pr", "gamma-ws"], env=gamma_env_git, check=True)
        self.assertTrue(
            wait_until(
                lambda: os.path.isfile(self.browser_log)
                and read_text(self.browser_log).strip() == "https://gitlab.corp.example/platform/gamma/-/merge_requests/77"
            )
        )
        self.sb.run_cmd(["git", "-C", self.ws_gamma["dir"], "remote", "remove", "origin"], check=True)
        self.sb.run_cmd(["git", "-C", self.ws_gamma["dir"], "config", 'branch.feat/wip]"1.prurl', "file:///etc/passwd"], check=True)
        with open(self.browser_log, "w", encoding="utf-8"): pass
        self.assertNotEqual(self.sb.run_cmd([ide_bin, "pr", "gamma-ws"], env=gamma_env_git, check=False).returncode, 0)
        self.assertEqual(read_text(self.browser_log), "")
        shutil.rmtree(os.path.join(self.ws_gamma["dir"], ".git"))

        wt2_dir = os.path.join(self.sb.root, "alpha-wt2")
        self.sb.run_cmd(["git", "-C", self.ws_alpha["dir"], "worktree", "add", "-q", "-b", "feat/wt2", wt2_dir], check=True)
        self.sb.make_ws("alpha-sub-ws", ai_cmd="sleep 300")
        self.sb.tmux("set-option", "-q", "-t", "=alpha-sub-ws:", "@ide_workdir", os.path.join(self.ws_alpha["dir"], "sub"), check=True)
        self.sb.make_ws("alpha-wt2-ws", ai_cmd="sleep 300")
        self.sb.tmux("set-option", "-q", "-t", "=alpha-wt2-ws:", "@ide_workdir", wt2_dir, check=True)

        idle_wt_prev = ANSI_STRIP_RE.sub("", self.sb.run_cmd([ide_bin, "_internal", "session-preview", "alpha-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout)
        idle_wt_list = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout.splitlines()
        self.assertNotIn("Warning  : Shared worktree", idle_wt_prev)
        self.assertFalse(any("alpha-ws" in ln and ln.rstrip().endswith(" !") for ln in idle_wt_list))

        self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        work_wt_prev_raw = self.sb.run_cmd([ide_bin, "_internal", "session-preview", "alpha-sub-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        work_wt_prev = ANSI_STRIP_RE.sub("", work_wt_prev_raw)
        wt2_prev = ANSI_STRIP_RE.sub("", self.sb.run_cmd([ide_bin, "_internal", "session-preview", "alpha-wt2-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout)
        work_wt_list = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout.splitlines()
        self.assertIn("Warning  : Shared worktree with alpha-ws", work_wt_prev)
        self.assertIn("\x1b[38;2;181;137;0mShared worktree with alpha-ws", work_wt_prev_raw)
        self.assertNotIn("Warning  : Shared worktree", wt2_prev)
        self.assertTrue(any("alpha-ws" in ln and ln.rstrip().endswith(" !") for ln in work_wt_list))
        self.assertTrue(any("alpha-sub-ws" in ln and ln.rstrip().endswith(" !") for ln in work_wt_list))
        self.assertFalse(any("alpha-wt2-ws" in ln and ln.rstrip().endswith(" !") for ln in work_wt_list))
        self.sb.run_cmd([ide_bin, "quit", "--force", "alpha-sub-ws", "alpha-wt2-ws", "delta-ws", "shell-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)

    def test_09_cross_session_send_switch_and_altn_launcher(self) -> None:
        ide_bin = self.sb.ide_bin
        recv_beta_sw = os.path.join(self.sb.root, "ai_recv_beta_sw.txt")
        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            self.ws_beta["ai"],
            "-c",
            self.ws_beta["dir"],
            f"/bin/sh -c 'stty -echo -icanon min 1 time 0; exec cat > {recv_beta_sw}'",
            check=True,
        )
        time.sleep(0.1)
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
        self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
        self._read_pty_chunk(0.1)
        beta_mod = os.path.join(self.ws_beta["dir"], "sub", "mod.py")
        self.sb.run_cmd(
            [ide_bin, "send", "--ref", f"{beta_mod}:5-7", "--switch", "beta-ws"],
            env={**self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), "IDE_CLIENT": self.client_name},
            check=True,
        )
        self._read_pty_chunk(0.15)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "beta-ws")
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=beta-ws:", "#{@ide_role}"), "ai")
        self.assertTrue(wait_until(lambda: os.path.isfile(recv_beta_sw) and "@sub/mod.py#L5-L7 " in read_text(recv_beta_sw)))
        sw_stream = read_text(recv_beta_sw).replace("\x1b[200~", "").replace("\x1b[201~", "")
        self.assertEqual(sw_stream, "@sub/mod.py#L5-L7 ")

        spawn_dir = os.path.join(self.sb.thome, "projects", "spawned-ws")
        os.makedirs(spawn_dir, exist_ok=True)
        mock_zoxide = os.path.join(self.sb.root, "mock-zoxide.sh")
        with open(mock_zoxide, "w", encoding="utf-8") as zf:
            zf.write(f'#!/bin/sh\nif [ "$1" = "query" ] && [ "$2" = "-l" ]; then printf "%s\\n" {shlex.quote(spawn_dir)}; fi\n')
        os.chmod(mock_zoxide, 0o755)

        altn_state = os.path.join(self.sb.root, "altn_state.txt")
        altn_fzf = os.path.join(self.sb.root, "altn-fzf.py")
        with open(altn_fzf, "w", encoding="utf-8") as af:
            af.write(
                "#!/usr/bin/env python3\n"
                "import os, sys\n"
                f"st_path = {altn_state!r}\n"
                "step = int(open(st_path).read().strip()) if os.path.isfile(st_path) else 0\n"
                "open(st_path, 'w').write(str(step + 1))\n"
                "lines = [l.rstrip('\\n') for l in sys.stdin if l.strip()]\n"
                "args = ' '.join(sys.argv[1:])\n"
                "if step == 0:\n"
                "    assert 'ctrl-y:execute-silent' in args and 'ctrl-o:execute-silent' in args and 'alt-n' in args and 'alt-o' in args and 'alt-r' in args and '--bind=f1:execute(' in args and '--bind=f5:' in args, f'missing triage/launcher/CUA binds: {args}'\n"
                "    assert '--border=rounded' in args and '--border-label-pos=bottom' in args and '--border-label= Enter: switch · Ctrl+a/e/t: pane · Ctrl+y: ack · Ctrl+o: PR · Alt+n: new · Alt+o: open · Alt+r: agent · Ctrl+x: quit · F1: help · Alt+w: close ' in args and '--header=' not in args, f'missing bottom border-label on step 0: {args}'\n"
                "    print('alt-o')\n"
                "    print(lines[0])\n"
                "elif step == 1:\n"
                "    assert '--prompt=Open IDE > ' in args and '--border=rounded' in args and '--border-label-pos=bottom' in args and '--border-label= Enter: launch · Alt+n: new · Esc: back to sessions ' in args and '--color=label:#586E75' in args and 'border:#586E75' in args and '--header=' not in args, f'expected Open IDE prompt and bottom border-label on step 1: {args}'\n"
                "    sys.exit(130)\n"
                "elif step == 2:\n"
                "    assert '--prompt=IDE > ' in args and '--border-label-pos=bottom' in args and '--border-label= Enter: switch · Ctrl+a/e/t: pane · Ctrl+y: ack · Ctrl+o: PR · Alt+n: new · Alt+o: open · Alt+r: agent · Ctrl+x: quit · F1: help · Alt+w: close ' in args, f'Esc from Alt+o did not return to session list: {args}'\n"
                "    print('alt-o')\n"
                "elif step == 3:\n"
                "    assert '--border=rounded' in args and '--border-label-pos=bottom' in args and '--border-label= Enter: launch · Alt+n: new · Esc: back to sessions ' in args, f'expected bottom border-label on step 3: {args}'\n"
                "    picked = next(l for l in lines if 'spawned-ws' in l)\n"
                "    print(picked)\n"
            )
        os.chmod(altn_fzf, 0o755)

        self.sb.run_cmd(
            [ide_bin, "switch", "beta-ws"],
            env={
                **self.sb.sess_env("beta-ws", self.ws_beta["ed"]),
                "IDE_NO_POPUP": "1",
                "IDE_FZF_BIN": altn_fzf,
                "IDE_ZOXIDE_BIN": mock_zoxide,
                "IDE_CLIENT": self.client_name,
                "COLUMNS": "160",
            },
            check=True,
        )
        self._read_pty_chunk(0.2)
        self.assertEqual(read_text(altn_state).strip(), "4")
        self.assertEqual(self.sb.tmux("has-session", "-t", "=spawned-ws", check=False).returncode, 0)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "spawned-ws")

        empty_zoxide = os.path.join(self.sb.root, "empty-zoxide.sh")
        with open(empty_zoxide, "w", encoding="utf-8") as ez:
            ez.write("#!/bin/sh\nexit 1\n")
        os.chmod(empty_zoxide, 0o755)
        home_fb_dir = os.path.join(self.sb.thome, "fallback-ws")
        os.makedirs(home_fb_dir, exist_ok=True)
        fb_state = os.path.join(self.sb.root, "fb_state.txt")
        fb_fzf = os.path.join(self.sb.root, "fb-fzf.py")
        with open(fb_fzf, "w", encoding="utf-8") as ff:
            ff.write(
                "#!/usr/bin/env python3\n"
                "import os, sys\n"
                f"st_path = {fb_state!r}\n"
                "step = int(open(st_path).read().strip()) if os.path.isfile(st_path) else 0\n"
                "open(st_path, 'w').write(str(step + 1))\n"
                "lines = [l.rstrip('\\n') for l in sys.stdin if l.strip()]\n"
                "if step == 0:\n"
                "    print('alt-o')\n"
                "else:\n"
                "    picked = next(l for l in lines if 'fallback-ws' in l)\n"
                "    print(picked)\n"
            )
        os.chmod(fb_fzf, 0o755)
        self.sb.run_cmd(
            [ide_bin, "switch", "spawned-ws"],
            env={
                **self.sb.sess_env("spawned-ws"),
                "IDE_NO_POPUP": "1",
                "IDE_FZF_BIN": fb_fzf,
                "IDE_ZOXIDE_BIN": empty_zoxide,
                "IDE_CLIENT": self.client_name,
            },
            check=True,
        )
        self._read_pty_chunk(0.2)
        self.assertEqual(self.sb.tmux("has-session", "-t", "=fallback-ws", check=False).returncode, 0)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "fallback-ws")

    def test_10_quota_fleet_state_and_shell_guard(self) -> None:
        ide_bin = self.sb.ide_bin
        now_epoch = int(time.time())
        notif_base_env = self._notif_base_env()
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_alpha["ai"], "-c", self.ws_alpha["dir"], "exec sleep 300", check=True)
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_beta["ai"], "-c", self.ws_beta["dir"], "exec sleep 300", check=True)
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_gamma["ai"], "-c", self.ws_gamma["dir"], "exec sleep 300", check=True)
        self.assertTrue(
            wait_until(
                lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ai"], "#{pane_current_command}") == "sleep"
                and self.sb.tmux_out("display-message", "-p", "-t", self.ws_beta["ai"], "#{pane_current_command}") == "sleep"
                and self.sb.tmux_out("display-message", "-p", "-t", self.ws_gamma["ai"], "#{pane_current_command}") == "sleep"
            )
        )
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
        self._read_pty_chunk(0.15)
        self.sb.run_cmd([ide_bin, "quit", "--force", "spawned-ws", "fallback-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
        with open(self.notify_hook_log, "w", encoding="utf-8"): pass
        with open(self.os_notify_log, "w", encoding="utf-8"): pass

        self.sb.run_cmd([ide_bin, "state", "running", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        self.sb.run_cmd([ide_bin, "state", "idle", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True)
        self.sb.run_cmd([ide_bin, "state", "quota", "alpha-ws"], env={**notif_base_env, "IDE_NOTIFY": "always"}, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "quota")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_attn"), "0")
        self.assertEqual(self.sb.tmux_out("show-options", "-gqv", "@ide_attn_summary"), "")
        time.sleep(0.1)
        self.assertEqual(read_text(self.notify_hook_log), "")
        self.assertEqual(read_text(self.os_notify_log), "")

        self.sb.tmux("set-option", "-q", "-t", "=alpha-ws:", "@ide_ai_state_ts", str(now_epoch - 720), check=True)
        self.sb.run_cmd([ide_bin, "state", "quota", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state_ts"), str(now_epoch - 720))

        quota_order = self.sb.run_cmd([ide_bin, "list", "--plain"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout.splitlines()
        self.assertEqual(quota_order, ["beta-ws", "alpha-ws", "gamma-ws"])
        quota_list = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        self.assertIn("QUOTA 12m", quota_list)
        quota_prev = self.sb.run_cmd([ide_bin, "_internal", "session-preview", "alpha-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        self.assertIn("QUOTA 12m", quota_prev)

        self.sb.run_cmd([ide_bin, "_internal", "ack-hook", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "quota")
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_alpha["ai"], "-c", self.ws_alpha["dir"], "exec /bin/sh", check=True)
        self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ai"], "#{pane_current_command}") == "sh"))
        shell_after_quota = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout.splitlines()
        self.assertTrue(any("alpha-ws" in ln and "SHELL" in ln for ln in shell_after_quota))
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_state"), "")

    def test_11_adversarial_regressions_f02_to_f13(self) -> None:
        ide_bin = self.sb.ide_bin

        # (10a) F-02
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_alpha["ai"], "-c", self.ws_alpha["dir"], "exec sleep 300", check=True)
        self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ai"], "#{pane_current_command}") == "sleep"))
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=beta-ws", check=True)
        self.sb.tmux("select-pane", "-t", self.ws_beta["ai"], check=True)
        self.assertTrue(wait_until(lambda: (drain_pty(self.client_mfd) or "focused" in self.sb.tmux_out("list-clients", "-t", "=beta-ws", "-F", "#{client_flags}"))))
        bg_win_id = self.sb.tmux_out("new-window", "-P", "-F", "#{window_id}", "-t", "=beta-ws", "-n", "scratch", "exec sleep 300")
        drain_pty(self.client_mfd)
        self.sb.run_cmd([ide_bin, "state", "done", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), "1")
        self.sb.run_cmd([ide_bin, "list", "--plain"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), "1")
        self.sb.tmux("kill-window", "-t", bg_win_id, check=True)
        drain_pty(self.client_mfd)
        self.sb.run_cmd([ide_bin, "list", "--plain"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_attn"), "0")

        # (10b) F-06
        long_dirty_msg = "[\x1b[32mOK\x1b[0m] \x9b31mRate limit\x9b0m\t\nhit: " + ("x" * 180)
        self.sb.run_cmd([ide_bin, "state", "quota", "--message", long_dirty_msg, "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        stored_msg = self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_msg")
        self.assertTrue(stored_msg.startswith("[OK] Rate limit hit: "))
        self.assertNotIn("\x1b", stored_msg)
        self.assertNotIn("\x9b", stored_msg)
        self.assertNotIn("\t", stored_msg)
        self.assertEqual(len(stored_msg), 160)
        self.assertTrue(stored_msg.endswith("…"))
        self.sb.run_cmd([ide_bin, "state", "quota", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_msg"), stored_msg)
        prev_msg_out = ANSI_STRIP_RE.sub("", self.sb.run_cmd([ide_bin, "_internal", "session-preview", "alpha-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout)
        self.assertIn("Message  : [OK] Rate limit hit:", prev_msg_out)
        self.sb.run_cmd([ide_bin, "state", "running", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_msg"), "")
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
        drain_pty(self.client_mfd)
        self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Approve rm -rf build?", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.sb.run_cmd([ide_bin, "ack", "alpha-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_msg"), "Approve rm -rf build?")
        self.sb.run_cmd([ide_bin, "state", "done", "--message", "All tests green", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_msg"), "All tests green")
        self.sb.run_cmd([ide_bin, "ack", "alpha-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_ai_msg"), "")

        # (10c) F-05
        if shutil.which("nvim"):
            ws_pop_dirty = self.sb.make_ws("pop-dirty-ws", ai_cmd="sleep 300")
            self.sb.make_ws("pop-clean-ws", ai_cmd="sleep 300")
            pop_sock = self.sb.tmux_out("show-options", "-qv", "-t", "=pop-dirty-ws:", "@ide_socket")
            pop_file = os.path.join(ws_pop_dirty["dir"], "unsaved_pop.txt")
            self.sb.tmux(
                "respawn-pane",
                "-k",
                "-t",
                ws_pop_dirty["ed"],
                "-c",
                ws_pop_dirty["dir"],
                f"nvim --headless -u NONE -i NONE --listen {shlex.quote(pop_sock)} -c {shlex.quote('edit ' + pop_file)} -c \"call setline(1, 'unsaved')\"",
                check=True,
            )
            self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(pop_sock, "&modified", "1")))
            self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
            drain_pty(self.client_mfd)
            r_pop_q = self.sb.run_cmd(
                [ide_bin, "quit", "pop-dirty-ws", "pop-clean-ws"],
                env={**self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), "IDE_IN_POPUP": "1", "IDE_CLIENT": self.client_name},
                check=False,
            )
            self.assertNotEqual(r_pop_q.returncode, 0)
            self.assertNotEqual(self.sb.tmux("has-session", "-t", "=pop-clean-ws", check=False).returncode, 0)
            self.assertEqual(self.sb.tmux("has-session", "-t", "=pop-dirty-ws", check=False).returncode, 0)
            self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "gamma-ws")
            self.assertIn("Unsaved changes", self.sb.tmux_out("show-options", "-qv", "-t", "=pop-dirty-ws:", "@ide_quit_err"))
            pop_lines = ANSI_STRIP_RE.sub("", self.sb.run_cmd([ide_bin, "_internal", "sessions-lines", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout)
            self.assertIn("[unsaved]", pop_lines)
            pop_prev = ANSI_STRIP_RE.sub("", self.sb.run_cmd([ide_bin, "_internal", "session-preview", "pop-dirty-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout)
            self.assertIn("Warning  : Unsaved changes in 1 buffer(s)", pop_prev)
            subprocess.run(["nvim", "--headless", "--server", pop_sock, "--remote-send", "<C-\\><C-n>:write!<CR>"], env=self.sb.base_env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=5, check=True)
            self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(pop_sock, "&modified", "0")))
            pop_prev_clean = ANSI_STRIP_RE.sub("", self.sb.run_cmd([ide_bin, "_internal", "session-preview", "pop-dirty-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout)
            self.assertNotIn("Unsaved changes", pop_prev_clean)
            self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=pop-dirty-ws:", "@ide_quit_err"), "")
            self.sb.run_cmd([ide_bin, "quit", "pop-dirty-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)

        # (10d) F-07
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_alpha["ai"], "-c", self.ws_alpha["dir"], "exec /bin/sh", check=True)
        self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ai"], "#{pane_current_command}") == "sh"))
        r_bare_send = self.sb.run_cmd([ide_bin, "send", "--text", "echo PWNED_BARE_SHELL", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=False)
        self.assertNotEqual(r_bare_send.returncode, 0)
        self.assertIn("idle shell prompt", r_bare_send.stderr)
        self.assertNotIn("PWNED_BARE_SHELL", self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_alpha["ai"]))

        recv_bp = os.path.join(self.sb.root, "ai_recv_bp.txt")
        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            self.ws_alpha["ai"],
            "-c",
            self.ws_alpha["dir"],
            f"/bin/sh -c 'stty -echo -icanon min 1 time 0; exec cat > {recv_bp}'",
            check=True,
        )
        time.sleep(0.1)
        self.sb.run_cmd([ide_bin, "send", "--no-focus", "--text", "safe\x1b[20\x1b[201~1~mid\x1b[200~end\x9b201~!", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertTrue(wait_until(lambda: os.path.isfile(recv_bp) and "safe" in read_text(recv_bp)))
        bp_inner = read_text(recv_bp)
        if bp_inner.startswith("\x1b[200~"):
            bp_inner = bp_inner[len("\x1b[200~") :]
        if bp_inner.endswith("\x1b[201~"):
            bp_inner = bp_inner[: -len("\x1b[201~")]
        self.assertEqual(bp_inner, "safemidend!")

        # (10e) F-08
        with open(self.browser_log, "w", encoding="utf-8"): pass
        with open(self.rules_file, "w", encoding="utf-8") as rf:
            rf.write(
                'ide_resolve_link() {\n'
                '  case "$1" in\n'
                '    badflag) echo "-aCalculator" ;;\n'
                '    badjs) echo "javascript:alert(1)" ;;\n'
                '    goodurl) echo "https://example.com/safe-target" ;;\n'
                "  esac\n"
                "}\n"
            )
        link_env_f08 = {**self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), "IDE_BROWSER": self.mock_browser}
        self.assertNotEqual(self.sb.run_cmd([ide_bin, "_internal", "open-link", "", "badflag", self.ws_gamma["dir"], "gamma-ws"], env=link_env_f08, check=False).returncode, 0)
        self.assertNotEqual(self.sb.run_cmd([ide_bin, "_internal", "open-link", "", "badjs", self.ws_gamma["dir"], "gamma-ws"], env=link_env_f08, check=False).returncode, 0)
        self.assertEqual(read_text(self.browser_log), "")
        self.sb.run_cmd([ide_bin, "_internal", "open-link", "", "goodurl", self.ws_gamma["dir"], "gamma-ws"], env=link_env_f08, check=True)
        self.assertTrue(wait_until(lambda: read_text(self.browser_log).strip() == "https://example.com/safe-target"))

        # (10f) F-09
        open(os.path.join(self.sb.thome, ".zshrc"), "a", encoding="utf-8").close()
        spaced_dir = os.path.join(self.sb.root, "dir with spaces")
        os.makedirs(spaced_dir, exist_ok=True)
        spaced_cli = os.path.join(spaced_dir, "custom agent")
        spaced_marker = os.path.join(self.sb.root, "spaced_agent_ran.txt")
        with open(spaced_cli, "w", encoding="utf-8") as sf:
            sf.write(f"#!/bin/sh\necho ok > {shlex.quote(spaced_marker)}\nexec sleep 300\n")
        os.chmod(spaced_cli, 0o755)
        f09_ws_dir = os.path.join(self.sb.root, "f09-spaced-ws")
        os.makedirs(f09_ws_dir, exist_ok=True)
        self.sb.run_cmd([ide_bin, "--detach", "--agent", spaced_cli, f09_ws_dir], env=self.sb.base_env, check=True)
        self.assertTrue(wait_until(lambda: os.path.isfile(spaced_marker), timeout=3.0))
        self.sb.run_cmd([ide_bin, "quit", "--force", "f09-spaced-ws"], env=self.sb.base_env, check=True)

        f09_fb_dir = os.path.join(self.sb.root, "f09-fb-ws")
        os.makedirs(f09_fb_dir, exist_ok=True)
        mock_claude_dir = os.path.join(self.sb.root, "mock_claude_bin")
        os.makedirs(mock_claude_dir, exist_ok=True)
        for sys_tool in ("tmux", "bash", "sh", "zsh", "python3", "env", "sleep", "mktemp", "rm", "ps"):
            real_t = shutil.which(sys_tool)
            if real_t and not os.path.exists(os.path.join(mock_claude_dir, sys_tool)):
                os.symlink(real_t, os.path.join(mock_claude_dir, sys_tool))
        fb_claude_marker = os.path.join(self.sb.root, "fb_claude_ran.txt")
        with open(os.path.join(mock_claude_dir, "claude"), "w", encoding="utf-8") as cf:
            cf.write(f"#!/bin/sh\necho fallback_ok > {shlex.quote(fb_claude_marker)}\nexec sleep 300\n")
        os.chmod(os.path.join(mock_claude_dir, "claude"), 0o755)
        self.sb.run_cmd(
            [ide_bin, "--detach", f09_fb_dir],
            env={**self.sb.base_env, "IDE_STRICT_PATH": "1", "IDE_AI_CLI": "nonexistent-custom-ai-xyz", "PATH": mock_claude_dir},
            check=True,
        )
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=f09-fb-ws:", "@ide_ai_cli"), "claude")
        self.assertTrue(wait_until(lambda: os.path.isfile(fb_claude_marker), timeout=3.0))
        self.sb.run_cmd([ide_bin, "quit", "--force", "f09-fb-ws"], env=self.sb.base_env, check=True)

        f09_cwd_dir = os.path.join(self.sb.root, "f09-cwd-ws")
        os.makedirs(f09_cwd_dir, exist_ok=True)
        cwd_agent_marker = os.path.join(self.sb.root, "cwd_agent_ran.txt")
        with open(os.path.join(f09_cwd_dir, "local-agent-bin"), "w", encoding="utf-8") as lcf:
            lcf.write(f"#!/bin/sh\necho cwd_ok > {shlex.quote(cwd_agent_marker)}\nexec sleep 300\n")
        os.chmod(os.path.join(f09_cwd_dir, "local-agent-bin"), 0o755)
        subprocess.run(
            [ide_bin, "--detach", "--agent", "local-agent-bin", f09_cwd_dir],
            cwd=f09_cwd_dir,
            env={**self.sb.base_env, "IDE_STRICT_PATH": "1", "PATH": mock_claude_dir},
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            check=True,
        )
        self.assertTrue(wait_until(lambda: os.path.isfile(cwd_agent_marker), timeout=3.0))
        self.sb.run_cmd([ide_bin, "quit", "--force", "f09-cwd-ws"], env=self.sb.base_env, check=True)

        # (10g) F-04 & F-11
        self.sb.tmux("select-pane", "-t", self.ws_gamma["ed"], check=True)
        adhoc_pane = self.sb.tmux_out("split-window", "-h", "-P", "-F", "#{pane_id}", "-t", self.ws_gamma["ed"], "-c", self.ws_gamma["dir"], "exec sleep 300")
        self.assertEqual(self.sb.tmux_out("show-options", "-pqv", "-t", adhoc_pane, "@ide_role"), "")
        self.sb.run_cmd([ide_bin, "_internal", "status-click", "135", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=gamma-ws:", "#{pane_id}"), adhoc_pane)
        self.sb.tmux("resize-pane", "-Z", "-t", adhoc_pane, check=True)
        self.sb.run_cmd([ide_bin, "_internal", "status-click", "135", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=gamma-ws:", "#{window_zoomed_flag}"), "1")
        self.sb.tmux("resize-pane", "-Z", "-t", adhoc_pane, check=True)
        self.sb.run_cmd([ide_bin, "_internal", "toggle", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=gamma-ws:", "#{pane_id}"), self.ws_gamma["ai"])
        self.sb.run_cmd([ide_bin, "_internal", "toggle", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ai"]), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=gamma-ws:", "#{pane_id}"), adhoc_pane)
        self.sb.run_cmd([ide_bin, "_internal", "park", "editor", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        self.sb.run_cmd([ide_bin, "_internal", "park", "editor", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        self.assertEqual(
            self.sb.tmux_out("display-message", "-p", "-t", self.ws_gamma["ed"], "#{pane_top}"),
            self.sb.tmux_out("display-message", "-p", "-t", adhoc_pane, "#{pane_top}"),
        )
        self.sb.run_cmd([ide_bin, "_internal", "park", "term", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        self.sb.run_cmd([ide_bin, "_internal", "park", "editor", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        self.assertEqual(self.sb.tmux_out("list-panes", "-t", "=gamma-ws:", "-F", "#{pane_id}").splitlines(), [adhoc_pane])
        self.sb.run_cmd([ide_bin, "_internal", "park", "editor", "gamma-ws"], env=self.sb.sess_env("gamma-ws", adhoc_pane), check=True)
        vis_after_unpark = self.sb.tmux_out("list-panes", "-t", "=gamma-ws:", "-F", "#{pane_id}").splitlines()
        self.assertIn(adhoc_pane, vis_after_unpark)
        self.assertIn(self.ws_gamma["ed"], vis_after_unpark)
        self.sb.tmux("kill-pane", "-t", adhoc_pane, check=True)

        # (10h) F-13
        tab_ws_dir = os.path.join(self.sb.root, "dir\twith\ttab")
        os.makedirs(tab_ws_dir, exist_ok=True)
        self.sb.run_cmd(["git", "-C", tab_ws_dir, "init", "-q", "-b", "feat/tab-bs"], check=True)
        with open(os.path.join(tab_ws_dir, ".git", "config"), "a", encoding="utf-8") as gcf:
            gcf.write(
                "# Windows path comment ending in backslash C:\\\n"
                '[url "https://github.com/wrong/"]\n'
                "\tinsteadOf = corp\\\\\\\\\n"
                '[url "https://gitlab.com/acme/"]\n'
                '\tinsteadOf = "corp\\"bs\\\\\\\n  sp:"\n'
                "# Another backslash comment \\\n"
                '[remote "orig\\"in\\\\1"]\n'
                '\turl = "corp\\"bs\\\\  sp:tabrepo.git" # trailing comment \\\n'
                '[branch "feat/tab-bs"]\n'
                "\tpr = \\\n"
                "\t\t91 # inline comment ending in \\\n"
                '\tremote = "orig\\"in\\\\1"\n'
            )
        self.sb.tmux("set-option", "-q", "-t", "=beta-ws:", "@ide_workdir", tab_ws_dir, check=True)
        tab_list = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True).stdout
        self.assertIn("feat/tab-bs@91", tab_list)
        self.assertIn("beta-ws", tab_list)
        with open(self.browser_log, "w", encoding="utf-8"): pass
        self.sb.run_cmd([ide_bin, "pr", "beta-ws"], env={**self.sb.sess_env("beta-ws", self.ws_beta["ed"]), "IDE_BROWSER": self.mock_browser}, check=True)
        self.assertTrue(wait_until(lambda: read_text(self.browser_log).strip() == "https://gitlab.com/acme/tabrepo/-/merge_requests/91"))

        # (10i) tmux <= 3.4 utf8_stravis C0-octal escaping regression guard
        constants_src = read_text(str(REPO_ROOT / "internal" / "constants" / "constants.go"))
        self.assertIn('TmuxSep = "\\t__IDE_SEP__\\t"', constants_src)
        real_tmux_bin = require_tmux()
        tmux34_dir = os.path.join(self.sb.root, "tmux34_compat_bin")
        os.makedirs(tmux34_dir, exist_ok=True)
        tmux34_hits = os.path.join(self.sb.root, "tmux34_hits.log")
        tmux34_wrap = os.path.join(tmux34_dir, "tmux")
        with open(tmux34_wrap, "w", encoding="utf-8") as twf:
            twf.write(
                "#!/usr/bin/env python3\n"
                "import subprocess, sys\n"
                f"REAL_TMUX = {real_tmux_bin!r}\n"
                f"HIT_LOG = {tmux34_hits!r}\n"
                "FMT_CMDS = {'display-message', 'display', 'list-sessions', 'ls', 'list-panes', 'lsp', 'list-clients', 'lsc', 'list-windows', 'lsw'}\n"
                "r = subprocess.run([REAL_TMUX, *sys.argv[1:]], stdout=subprocess.PIPE, stderr=subprocess.PIPE)\n"
                "out = r.stdout\n"
                "if any(a in FMT_CMDS for a in sys.argv[1:]):\n"
                "    with open(HIT_LOG, 'a', encoding='utf-8') as hf:\n"
                "        hf.write('1\\n')\n"
                "    escaped = bytearray()\n"
                "    for b in out:\n"
                "        if b < 0x20 and b not in (0x09, 0x0a):\n"
                "            escaped.extend(f'\\\\{b:03o}'.encode('ascii'))\n"
                "        else:\n"
                "            escaped.append(b)\n"
                "    out = bytes(escaped)\n"
                "sys.stdout.buffer.write(out)\n"
                "sys.stderr.buffer.write(r.stderr)\n"
                "sys.exit(r.returncode)\n"
            )
        os.chmod(tmux34_wrap, 0o755)
        t34_path = f"{tmux34_dir}:{self.sb.base_env['PATH']}"
        env_t34_ed = {**self.sb.sess_env("beta-ws", self.ws_beta["ed"]), "PATH": t34_path}
        t34_plain = self.sb.run_cmd([ide_bin, "list", "--plain"], env=env_t34_ed, check=True).stdout.splitlines()
        self.assertTrue(t34_plain and t34_plain[0] == "beta-ws")
        self.assertTrue({"alpha-ws", "beta-ws", "gamma-ws"}.issubset(set(t34_plain)))
        t34_list = self.sb.run_cmd([ide_bin, "list"], env=env_t34_ed, check=True).stdout
        self.assertIn("feat/tab-bs@91", t34_list)
        self.assertIn("beta-ws", t34_list)
        panes_before_t34 = self.sb.tmux_out("list-panes", "-t", "=beta-ws:", "-F", "#{pane_id}").splitlines()
        self.sb.tmux("select-pane", "-t", self.ws_beta["ed"], check=True)
        self.sb.run_cmd([ide_bin, "_internal", "toggle", "beta-ws"], env=env_t34_ed, check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=beta-ws:", "#{@ide_role}"), "ai")
        self.sb.run_cmd([ide_bin, "_internal", "toggle", "beta-ws"], env={**self.sb.sess_env("beta-ws", self.ws_beta["ai"]), "PATH": t34_path}, check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=beta-ws:", "#{@ide_role}"), "editor")
        panes_after_t34 = self.sb.tmux_out("list-panes", "-t", "=beta-ws:", "-F", "#{pane_id}").splitlines()
        self.assertEqual(panes_after_t34, panes_before_t34)
        self.assertTrue(os.path.isfile(tmux34_hits) and len(read_text(tmux34_hits).splitlines()) >= 4)

        tmux_conf_txt = read_text(TMUX_CONF_SRC)
        for status_ev in ("MouseDown1Status", "DoubleClick1Status", "TripleClick1Status"):
            self.assertRegex(tmux_conf_txt, rf"bind -n {status_ev}\b.*mouse_status_range\}},.*_internal status-click")

        # (10j) External workspace hooks & launcher
        ext_parent = os.path.join(self.sb.root, "ext_mounts")
        env_parent = os.path.join(self.sb.root, "env_mounts")
        ws_frec = os.path.join(ext_parent, "ws-frecency")
        ws_unvis = os.path.join(ext_parent, "ws-unvisited")
        ws_deleted = os.path.join(ext_parent, "ws-deleted")
        ws_env_only = os.path.join(env_parent, "ws-env-only")
        home_top = os.path.join(self.sb.thome, "projects", "local-top")
        home_low = os.path.join(self.sb.thome, "projects", "local-low")
        home_unvis = os.path.join(self.sb.thome, "unvisited-home-dir")
        home_hidden = os.path.join(self.sb.thome, ".hidden-home-dir")
        for p_mk in (
            os.path.join(ws_frec, "src_tree", "deep", "pkg"),
            os.path.join(ws_unvis, "src_tree"),
            ws_env_only,
            home_top,
            home_low,
            home_unvis,
            home_hidden,
        ):
            os.makedirs(p_mk, exist_ok=True)

        ext_rules_path = os.path.join(self.sb.root, "ext_launcher_rules.sh")
        with open(ext_rules_path, "w", encoding="utf-8") as erf:
            erf.write(
                f"ide_workspace_dirs() {{\n"
                f"    printf '%s\\n' {shlex.quote(ws_frec)} {shlex.quote(ws_unvis)} {shlex.quote(ws_deleted)}\n"
                f"}}\n"
                f"ide_resolve_workspace() {{\n"
                f'    case "${{1%/}}" in\n'
                f"        {shlex.quote(ws_frec)}|ws-frecency) printf '%s\\n' {shlex.quote(os.path.join(ws_frec, 'src_tree'))}; return 0 ;;\n"
                f"        {shlex.quote(ws_unvis)}|ws-unvisited) printf '%s\\n' {shlex.quote(os.path.join(ws_unvis, 'src_tree'))}; return 0 ;;\n"
                f"    esac\n"
                f"    return 1\n"
                f"}}\n"
                f"ide_session_name() {{\n"
                f'    case "$1" in\n'
                f"        {shlex.quote(ext_parent)}/*)\n"
                f'            rem="${{1#{shlex.quote(ext_parent)}/}}"\n'
                f"            printf '%s\\n' \"${{rem%%/*}}\"\n"
                f"            return 0 ;;\n"
                f"    esac\n"
                f"    return 1\n"
                f"}}\n"
            )

        zox_all_bin = os.path.join(self.sb.root, "zox-all.sh")
        with open(zox_all_bin, "w", encoding="utf-8") as zab:
            zab.write(
                "#!/bin/sh\n"
                'if [ "$1" = "query" ] && [ "$2" = "-l" ] && [ "${3:-}" = "--all" ]; then\n'
                f"    printf '%s\\n' {shlex.quote(home_top)} {shlex.quote(os.path.join(ws_deleted, 'src_tree'))} "
                f"{shlex.quote(os.path.join(ws_frec, 'src_tree', 'deep', 'pkg'))} {shlex.quote(home_low)}\n"
                "    exit 0\n"
                "fi\n"
                "exit 1\n"
            )
        os.chmod(zox_all_bin, 0o755)

        self.sb.run_cmd(["go", "test", "-count=1", "-run", "TestCollectLauncherDirsFrecencyAndFallback", "./internal/sessions"], cwd=str(REPO_ROOT), check=True)

        no_fzf_dir = os.path.join(self.sb.root, "no_fzf_bin_10j")
        os.makedirs(no_fzf_dir, exist_ok=True)
        for tool_nm in ("bash", "python3", "tmux", "sh"):
            src_t = shutil.which(tool_nm)
            if src_t:
                os.symlink(src_t, os.path.join(no_fzf_dir, tool_nm))
        r_dir_nofzf = self.sb.run_cmd([ide_bin, "dir"], env={**self.sb.base_env, "IDE_STRICT_PATH": "1", "PATH": no_fzf_dir, "TMUX": "", "TMUX_PANE": ""}, check=False)
        self.assertNotEqual(r_dir_nofzf.returncode, 0)
        self.assertIn("fzf", r_dir_nofzf.stderr)
        r_dir_nontty = self.sb.run_cmd([ide_bin, "dir"], env={**self.sb.base_env, "TMUX": "", "TMUX_PANE": ""}, check=False)
        self.assertNotEqual(r_dir_nontty.returncode, 0)
        self.assertIn("interactive terminal", r_dir_nontty.stderr)
        r_new_nontty = self.sb.run_cmd([ide_bin, "new"], env={**self.sb.base_env, "TMUX": "", "TMUX_PANE": ""}, check=False)
        self.assertNotEqual(r_new_nontty.returncode, 0)
        self.assertIn("interactive terminal", r_new_nontty.stderr)

        stub_agy2 = os.path.join(self.sb.bin_dir, "agy")
        with open(stub_agy2, "w", encoding="utf-8") as sa2:
            sa2.write("#!/bin/sh\nexec sleep 300\n")
        os.chmod(stub_agy2, 0o755)
        new_pop_fzf = os.path.join(self.sb.root, "new-pop-fzf.py")
        new_pop_args_log = os.path.join(self.sb.root, "new_pop_args.log")
        with open(new_pop_fzf, "w", encoding="utf-8") as npf:
            npf.write(
                "#!/usr/bin/env python3\n"
                "import sys\n"
                f"with open({new_pop_args_log!r}, 'w', encoding='utf-8') as f:\n"
                "    f.write(' '.join(sys.argv[1:]))\n"
                "lines = [l.rstrip('\\n') for l in sys.stdin if l.strip()]\n"
                "picked = next(l for l in lines if 'ws-unvisited' in l)\n"
                "print(picked)\n"
            )
        os.chmod(new_pop_fzf, 0o755)
        stub_claude2 = os.path.join(self.sb.bin_dir, "claude")
        with open(stub_claude2, "w", encoding="utf-8") as sc2:
            sc2.write("#!/bin/sh\nexec sleep 300\n")
        os.chmod(stub_claude2, 0o755)
        ws_space_glob = os.path.join(env_parent, "ws [space] dir")
        os.makedirs(ws_space_glob, exist_ok=True)
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
        self._read_pty_chunk(0.1)
        self.sb.run_cmd(
            [ide_bin, "-o", "--2pane", "ws-un"],
            env={
                **self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]),
                "IDE_AI_CLI": "claude",
                "IDE_CLIENT": self.client_name,
                "IDE_FZF_BIN": new_pop_fzf,
                "IDE_ZOXIDE_BIN": zox_all_bin,
                "IDE_LINK_RULES": ext_rules_path,
                "IDE_WORKSPACE_DIRS": ws_space_glob,
            },
            check=True,
        )
        self._read_pty_chunk(0.2)
        self.assertTrue(os.path.isfile(new_pop_args_log))
        pop_fzf_args = read_text(new_pop_args_log)
        self.assertIn("--prompt=Open IDE > ", pop_fzf_args)
        self.assertIn("Esc: cancel", pop_fzf_args)
        self.assertIn("--query=ws-un", pop_fzf_args)
        self.assertEqual(self.sb.tmux("has-session", "-t", "=ws-unvisited", check=False).returncode, 0)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=ws-unvisited:", "@ide_workdir"), os.path.realpath(os.path.join(ws_unvis, "src_tree")))
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=ws-unvisited:", "@ide_layout_mode"), "2pane")
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=ws-unvisited:", "@ide_ai_cli"), "claude")
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "ws-unvisited")
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=gamma-ws", check=True)
        self.sb.run_cmd([ide_bin, "quit", "--force", "ws-unvisited"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)

        space_pick_fzf = os.path.join(self.sb.root, "space-pick-fzf.py")
        with open(space_pick_fzf, "w", encoding="utf-8") as spf:
            spf.write(
                "#!/usr/bin/env python3\n"
                "import sys\n"
                "lines = [l.rstrip('\\n') for l in sys.stdin if l.strip()]\n"
                "picked = next(l for l in lines if 'ws [space] dir' in l)\n"
                "print('')\n"
                "print(picked)\n"
            )
        os.chmod(space_pick_fzf, 0o755)
        empty_zox = os.path.join(self.sb.root, "empty-zoxide-10j.sh")
        with open(empty_zox, "w", encoding="utf-8") as ez:
            ez.write("#!/bin/sh\nexit 1\n")
        os.chmod(empty_zox, 0o755)
        self.sb.run_cmd(
            [ide_bin, "-o", "--detach"],
            env={
                **self.sb.base_env,
                "TMUX": "",
                "TMUX_PANE": "",
                "IDE_FZF_BIN": space_pick_fzf,
                "IDE_WORKSPACE_DIRS": ws_space_glob,
                "IDE_ZOXIDE_BIN": empty_zox,
                "IDE_LINK_RULES": os.path.join(self.sb.root, "no_rules.sh"),
            },
            check=True,
        )
        sp_sess_name = "ws-space-dir"
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", f"={sp_sess_name}:", "@ide_workdir"), os.path.realpath(ws_space_glob))
        self.sb.run_cmd([ide_bin, "quit", "--force", sp_sess_name], env={**self.sb.base_env, "TMUX": ""}, check=True)

        zero_esc_fzf = os.path.join(self.sb.root, "zero_esc_fzf_10j.py")
        with open(zero_esc_fzf, "w", encoding="utf-8") as zef:
            zef.write("#!/usr/bin/env python3\nimport sys\nsys.exit(130)\n")
        os.chmod(zero_esc_fzf, 0o755)
        slow_rules = os.path.join(self.sb.root, "slow_rules.sh")
        with open(slow_rules, "w", encoding="utf-8") as srf:
            srf.write("ide_workspace_dirs() { sleep 5; }\n")
        t0_hook = time.monotonic()
        r_slow = self.sb.run_cmd(
            [ide_bin, "-o", "--detach"],
            env={**self.sb.base_env, "TMUX": "", "TMUX_PANE": "", "IDE_FZF_BIN": zero_esc_fzf, "IDE_ZOXIDE_BIN": empty_zox, "IDE_LINK_RULES": slow_rules},
            check=True,
        )
        dt_hook = time.monotonic() - t0_hook
        self.assertEqual(r_slow.returncode, 0)
        self.assertLess(dt_hook, 3.0)

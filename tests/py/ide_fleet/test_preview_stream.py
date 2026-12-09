"""Integration tests for dynamic streaming _internal session-preview --follow and real fzf."""

from __future__ import annotations

import os
import re
import select
import shlex
import shutil
import subprocess
import sys
import time
import unittest

from ide_fleet.harness import (
    FleetSandbox,
    read_text,
    require_tmux,
    wait_until,
)

ANSI_STRIP_RE = re.compile(r"\x1b(?:\[[0-9;?]*[A-Za-z~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[()][A-Z0-9])")


class TestPreviewStream(unittest.TestCase):
    """Section 11: streaming session-preview --follow, orphan exit, SGR slice, and live fzf."""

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

    def test_01_cli_error_guards_and_terminating_targets(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        for bad_prev_args in (
            ["_internal"],
            ["_internal", "session-preview"],
            ["_internal", "session-preview", "--follow"],
            ["_internal", "session-preview", "--follow", "--"],
            ["--follow"],
            ["list", "--follow"],
            ["list", "--plain", "--json"],
        ):
            r_bad = self.sb.run_cmd([ide_bin, *bad_prev_args], env=down_env, check=False)
            self.assertNotEqual(r_bad.returncode, 0, f"expected non-zero for {bad_prev_args}")

        for valid_order_args in (
            ["_internal", "session-preview", "--follow", "--", "no-such-dyn-ws"],
            ["_internal", "session-preview", "--", "no-such-dyn-ws"],
        ):
            r_order = self.sb.run_cmd(
                [ide_bin, *valid_order_args],
                env={**down_env, "IDE_PREVIEW_INTERVAL": "0.05"},
                check=True,
            )
            self.assertIn("Session is no longer active.", r_order.stdout)

        for term_target in ("", "no-such-dyn-ws", "plain-non-ide"):
            t0_term = time.monotonic()
            r_term = self.sb.run_cmd(
                [ide_bin, "_internal", "session-preview", "--follow", "--", term_target],
                env={**down_env, "IDE_PREVIEW_INTERVAL": "0.05"},
                check=True,
            )
            dt_term = time.monotonic() - t0_term
            self.assertLess(dt_term, 3.0)
            if term_target == "plain-non-ide":
                self.assertIn("plain-non-ide", r_term.stdout)
            else:
                self.assertIn("Session is no longer active.", r_term.stdout)

    def test_02_streaming_follow_and_session_kill_and_sgr_slice(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        ws_dyn = self.sb.make_ws(
            "dyn-ws",
            ai_cmd="exec /bin/sh",
            ed_cmd="exec sleep 300",
            ai_cli="claude",
            git_branch="feat/dyn-preview",
            git_dirty=False,
            in_home=True,
        )
        ws_dyn_peer = self.sb.make_ws("dyn-peer-ws", ai_cmd="exec sleep 300", ai_cli="codex")
        self.sb.tmux("set-option", "-q", "-t", "=dyn-peer-ws:", "@ide_workdir", ws_dyn["dir"], check=True)
        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            ws_dyn["ai"],
            "-c",
            ws_dyn["dir"],
            "/bin/sh -c 'i=1; while [ $i -le 45 ]; do printf \"SCROLL_ROW_%02d\\n\" \"$i\"; i=$((i+1)); done; printf \"DYN_BOTTOM_STAGE_1\\n\"; sleep 300'",
            check=True,
        )
        self.assertTrue(wait_until(lambda: "DYN_BOTTOM_STAGE_1" in self.sb.tmux_out("capture-pane", "-p", "-t", ws_dyn["ai"]), timeout=4.0))

        r_fitted = self.sb.run_cmd(
            [ide_bin, "_internal", "session-preview", "dyn-ws"],
            env={
                **self.sb.sess_env("dyn-ws", ws_dyn["ed"]),
                "NO_COLOR": "",
                "FZF_PREVIEW_COLUMNS": "48",
                "FZF_PREVIEW_LINES": "16",
            },
            check=True,
        )
        fitted_clean_lines = [ANSI_STRIP_RE.sub("", ln) for ln in r_fitted.stdout.splitlines()]
        self.assertTrue(any("dyn-ws" in ln for ln in fitted_clean_lines))
        self.assertTrue(any("DYN_BOTTOM_STAGE_1" in ln for ln in fitted_clean_lines))
        self.assertNotIn("SCROLL_ROW_01", "\n".join(fitted_clean_lines))
        self.assertLessEqual(len(fitted_clean_lines), 16)

        dyn_vcs_log = os.path.join(self.sb.root, "dyn_vcs_hits.log")
        dyn_rules = os.path.join(self.sb.root, "dyn_vcs_rules.sh")
        with open(dyn_rules, "w", encoding="utf-8") as drf:
            drf.write(
                f'ide_vcs_summary() {{ printf "1\\n" >> {shlex.quote(dyn_vcs_log)}; echo "feat/dyn-preview|0|feat/dyn-preview (clean)|"; }}\n'
            )

        p_rfd, p_wfd = os.pipe()
        os.set_blocking(p_rfd, False)
        follow_env = {
            **self.sb.sess_env("dyn-ws", ws_dyn["ed"]),
            "NO_COLOR": "",
            "IDE_PREVIEW_INTERVAL": "0.06",
            "IDE_LINK_RULES": dyn_rules,
            "FZF_PREVIEW_COLUMNS": "64",
            "FZF_PREVIEW_LINES": "22",
        }
        follow_proc = subprocess.Popen(
            [ide_bin, "_internal", "session-preview", "--follow", "--", "dyn-ws"],
            stdin=subprocess.DEVNULL,
            stdout=p_wfd,
            stderr=subprocess.PIPE,
            env=follow_env,
            close_fds=True,
        )
        os.close(p_wfd)

        def drain_follow_pipe(wait_s: float = 0.0) -> str:
            if wait_s > 0:
                select.select([p_rfd], [], [], wait_s)
            chunks: list[bytes] = []
            while True:
                rdy, _, _ = select.select([p_rfd], [], [], 0)
                if not rdy:
                    break
                try:
                    data = os.read(p_rfd, 65536)
                    if not data:
                        break
                    chunks.append(data)
                except (BlockingIOError, OSError):
                    break
            return b"".join(chunks).decode("utf-8", "replace")

        try:
            acc_f1 = ""
            deadline_f1 = time.monotonic() + 4.0
            while time.monotonic() < deadline_f1 and "DYN_BOTTOM_STAGE_1" not in acc_f1:
                acc_f1 += drain_follow_pipe(0.05)
            self.assertIn("DYN_BOTTOM_STAGE_1", acc_f1)
            self.assertNotIn("\x1b[2J", acc_f1)

            time.sleep(0.20)
            self.assertEqual(drain_follow_pipe(0.0), "")
            vcs_hits_after_idle = len(read_text(dyn_vcs_log).splitlines()) if os.path.isfile(dyn_vcs_log) else 0
            self.assertEqual(vcs_hits_after_idle, 1)

            self.sb.tmux(
                "respawn-pane",
                "-k",
                "-t",
                ws_dyn["ai"],
                "-c",
                ws_dyn["dir"],
                "/bin/sh -c 'printf \"DYN_BOTTOM_STAGE_1\\nDYN_LIVE_STREAM_2\\n\"; sleep 300'",
                check=True,
            )
            self.assertTrue(wait_until(lambda: "DYN_LIVE_STREAM_2" in self.sb.tmux_out("capture-pane", "-p", "-t", ws_dyn["ai"])))
            self.sb.run_cmd([ide_bin, "state", "approval", "--message", "Approve live diff?", "dyn-ws"], env=self.sb.sess_env("dyn-ws", ws_dyn["ai"]), check=True)
            self.sb.run_cmd([ide_bin, "state", "running", "dyn-peer-ws"], env=self.sb.sess_env("dyn-peer-ws", ws_dyn_peer["ai"]), check=True)

            acc_f2 = ""
            deadline_f2 = time.monotonic() + 3.5
            while time.monotonic() < deadline_f2:
                acc_f2 += drain_follow_pipe(0.05)
                plain_f2 = ANSI_STRIP_RE.sub("", acc_f2)
                if (
                    "\x1b[2J" in acc_f2
                    and "DYN_LIVE_STREAM_2" in plain_f2
                    and "Approve live diff?" in plain_f2
                    and "Shared worktree with dyn-peer-ws" in plain_f2
                ):
                    break
            plain_f2 = ANSI_STRIP_RE.sub("", acc_f2)
            self.assertIn("\x1b[2J", acc_f2)
            self.assertIn("DYN_LIVE_STREAM_2", plain_f2)
            self.assertIn("ATTN", plain_f2)
            self.assertIn("Approve live diff?", plain_f2)
            self.assertIn("Shared worktree with dyn-peer-ws", plain_f2)

            t0_close = time.monotonic()
            os.close(p_rfd)
            p_rfd = -1
            rc_follow = follow_proc.wait(timeout=3.0)
            dt_close = time.monotonic() - t0_close
            follow_stderr = follow_proc.stderr.read().decode("utf-8", "replace") if follow_proc.stderr else ""
            if follow_proc.stderr:
                follow_proc.stderr.close()
            self.assertEqual(rc_follow, 0)
            self.assertEqual(follow_stderr, "")
            self.assertLess(dt_close, 2.0)
        finally:
            if p_rfd >= 0:
                try:
                    os.close(p_rfd)
                except OSError:
                    pass
            if follow_proc.poll() is None:
                follow_proc.kill()
                follow_proc.wait(timeout=2.0)

        # Killed session mid-stream
        ws_ephem_prev = self.sb.make_ws("ephem-prev-ws", ai_cmd="printf 'EPHEM_ALIVE\\n'; sleep 300")
        self.assertTrue(wait_until(lambda: "EPHEM_ALIVE" in self.sb.tmux_out("capture-pane", "-p", "-t", ws_ephem_prev["ai"])))
        ephem_proc = subprocess.Popen(
            [ide_bin, "_internal", "session-preview", "--follow", "ephem-prev-ws"],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            env={**self.sb.sess_env("dyn-ws", ws_dyn["ed"]), "IDE_PREVIEW_INTERVAL": "0.05"},
            text=True,
        )
        try:
            time.sleep(0.3)
            self.sb.run_cmd([ide_bin, "quit", "--force", "ephem-prev-ws"], env=down_env, check=True)
            ephem_out, ephem_err = ephem_proc.communicate(timeout=3.0)
            self.assertEqual(ephem_proc.returncode, 0)
            self.assertEqual(ephem_err, "")
            self.assertIn("EPHEM_ALIVE", ephem_out)
            self.assertIn("\x1b[2JSession is no longer active.", ephem_out)
        finally:
            if ephem_proc.poll() is None:
                ephem_proc.kill()
                ephem_proc.wait(timeout=2.0)

        # Multi-row SGR carry-over
        ws_sgr_slice = self.sb.make_ws("sgr-slice-ws", ai_cmd="exec sleep 300")
        self.sb.tmux("resize-window", "-t", ws_sgr_slice["win"], "-x", "80", "-y", "24", check=True)
        sgr_pane_w = int(self.sb.tmux_out("display-message", "-p", "-t", ws_sgr_slice["ai"], "#{pane_width}") or "40")
        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            ws_sgr_slice["ai"],
            "-c",
            ws_sgr_slice["dir"],
            f"/bin/sh -c 'printf \"\\033[38;2;42;161;152m\"; i=1; n={sgr_pane_w * 3 - 5}; while [ $i -le $n ]; do printf \"C\"; i=$((i+1)); done; printf \"\\033[0m\\n\"; sleep 300'",
            check=True,
        )
        self.assertTrue(wait_until(lambda: ("C" * 15) in self.sb.tmux_out("capture-pane", "-p", "-t", ws_sgr_slice["ai"])))
        r_sgr_sliced = self.sb.run_cmd(
            [ide_bin, "_internal", "session-preview", "sgr-slice-ws"],
            env={
                **self.sb.sess_env("sgr-slice-ws", ws_sgr_slice["ed"]),
                "NO_COLOR": "",
                "FZF_PREVIEW_COLUMNS": "60",
                "FZF_PREVIEW_LINES": "7",
            },
            check=True,
        )
        self.assertIn("\x1b[38;2;42;161;152mC", r_sgr_sliced.stdout)
        self.sb.run_cmd([ide_bin, "quit", "--force", "sgr-slice-ws"], env=down_env, check=True)

        # Subreaper orphan self-termination on Linux
        if sys.platform.startswith("linux"):
            subreaper_rc = subprocess.run(
                [
                    sys.executable,
                    "-c",
                    (
                        "import ctypes, os, select, subprocess, sys, time\n"
                        "libc = ctypes.CDLL('libc.so.6')\n"
                        "libc.prctl(36, 1, 0, 0, 0)\n"
                        "r_fd, w_fd = os.pipe()\n"
                        "ack_r, ack_w = os.pipe()\n"
                        "mid = os.fork()\n"
                        "if mid == 0:\n"
                        "    os.close(r_fd)\n"
                        "    os.close(ack_w)\n"
                        "    subprocess.Popen([sys.argv[1], '_internal', 'session-preview', '--follow', 'dyn-ws'], stdin=subprocess.DEVNULL, stdout=w_fd, stderr=subprocess.DEVNULL)\n"
                        "    os.read(ack_r, 1)\n"
                        "    os._exit(0)\n"
                        "os.close(ack_r)\n"
                        "rdy, _, _ = select.select([r_fd], [], [], 5.0)\n"
                        "assert rdy and os.read(r_fd, 4096), 'preview child did not emit initial frame'\n"
                        "os.write(ack_w, b'1')\n"
                        "os.close(ack_w)\n"
                        "os.waitpid(mid, 0)\n"
                        "deadline = time.monotonic() + 2.5\n"
                        "reaped = False\n"
                        "while time.monotonic() < deadline:\n"
                        "    try:\n"
                        "        wpid, _ = os.waitpid(-1, os.WNOHANG)\n"
                        "        if wpid > 0:\n"
                        "            reaped = True\n"
                        "            break\n"
                        "    except ChildProcessError:\n"
                        "        reaped = True\n"
                        "        break\n"
                        "    time.sleep(0.03)\n"
                        "os.close(r_fd)\n"
                        "os.close(w_fd)\n"
                        "assert reaped, 'preview child hung under PR_SET_CHILD_SUBREAPER after parent exit!'\n"
                    ),
                    ide_bin,
                ],
                env={**self.sb.sess_env("dyn-ws", ws_dyn["ed"]), "IDE_PREVIEW_INTERVAL": "0.05"},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(subreaper_rc.returncode, 0, f"subreaper failed: {subreaper_rc.stderr!r}")

        # Real fzf end-to-end ide -s dynamic preview inside tmux
        real_fzf_bin = shutil.which("fzf")
        if not real_fzf_bin:
            self.skipTest("fzf not installed")
        self.sb.tmux("set-environment", "-gu", "IDE_FZF_BIN", check=False)
        self.sb.run_cmd([ide_bin, "state", "running", "dyn-ws"], env=self.sb.sess_env("dyn-ws", ws_dyn["ai"]), check=True)
        custom_fzf_opts_file = os.path.join(self.sb.root, "custom_fzf.opts")
        with open(custom_fzf_opts_file, "w", encoding="utf-8") as cfof:
            cfof.write("--preview-wrap-sign='>>>=> '\n")
        switcher_env_flags = [
            "-e", f"HOME={self.sb.thome}",
            "-e", f"PATH={self.sb.base_env['PATH']}",
            "-e", f"XDG_CONFIG_HOME={self.sb.xdg_cfg}",
            "-e", f"XDG_CACHE_HOME={self.sb.xdg_cache}",
            "-e", f"XDG_RUNTIME_DIR={self.sb.xdg_run}",
            "-e", "IDE_NO_POPUP=1",
            "-e", f"IDE_FZF_BIN={real_fzf_bin}",
            "-e", "IDE_PREVIEW_INTERVAL=0.06",
            "-e", f"FZF_DEFAULT_OPTS_FILE={custom_fzf_opts_file}",
        ]
        sw_pane = self.sb.tmux_out(
            "new-window",
            "-d",
            "-P",
            "-F",
            "#{pane_id}",
            "-t",
            "=plain-non-ide",
            "-n",
            "fzf-live",
            *switcher_env_flags,
            f"{shlex.quote(ide_bin)} switch dyn-ws",
        )
        try:
            self.assertTrue(wait_until(lambda: "DYN_LIVE_STREAM_2" in self.sb.tmux_out("capture-pane", "-p", "-t", sw_pane), timeout=6.0))
            self.sb.tmux(
                "respawn-pane",
                "-k",
                "-t",
                ws_dyn["ai"],
                "-c",
                ws_dyn["dir"],
                "python3",
                "-c",
                "import time; print('REAL_FZF_DYNAMIC_UPDATE_OK', flush=True); time.sleep(300)",
                check=True,
            )
            self.sb.run_cmd([ide_bin, "state", "done", "--message", "Ship dynamic preview", "dyn-ws"], env=self.sb.sess_env("dyn-ws", ws_dyn["ai"]), check=True)
            self.assertTrue(
                wait_until(
                    lambda: (
                        "REAL_FZF_DYNAMIC_UPDATE_OK" in (cap := self.sb.tmux_out("capture-pane", "-p", "-t", sw_pane))
                        and "Ship dynamic preview" in cap
                        and "DYN_LIVE_STREAM_2" not in cap
                    ),
                    timeout=5.0,
                )
            )
            self.sb.tmux("resize-window", "-t", sw_pane, "-x", "114", "-y", "27", check=True)
            self.sb.tmux(
                "respawn-pane",
                "-k",
                "-t",
                ws_dyn["ai"],
                "-c",
                ws_dyn["dir"],
                "/bin/sh -c 'i=1; while [ $i -le 6 ]; do printf \"\\t\\t\\t\\tTAB_WRAP_%02d_xxxxxxxxxxxxxxxxxxxxxxxxxx\\n\" \"$i\"; i=$((i+1)); done; "
                "j=1; while [ $j -le 4 ]; do printf \"中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中中\\n\"; j=$((j+1)); done; "
                "printf \"ODD_CJK_TAB_BOTTOM_OK\\n\"; sleep 300'",
                check=True,
            )
            self.assertTrue(wait_until(lambda: "ODD_CJK_TAB_BOTTOM_OK" in self.sb.tmux_out("capture-pane", "-p", "-t", sw_pane), timeout=5.0))
            self.sb.tmux("send-keys", "-t", sw_pane, "Down", check=True)
            self.assertTrue(wait_until(lambda: " dyn-peer-ws" in self.sb.tmux_out("capture-pane", "-p", "-t", sw_pane), timeout=4.0))
            self.sb.tmux(
                "respawn-pane",
                "-k",
                "-t",
                ws_dyn_peer["ai"],
                "-c",
                ws_dyn["dir"],
                "/bin/sh -c 'printf \"PEER_ROW2_DYNAMIC_STREAM\\n\"; sleep 300'",
                check=True,
            )
            self.assertTrue(wait_until(lambda: "PEER_ROW2_DYNAMIC_STREAM" in self.sb.tmux_out("capture-pane", "-p", "-t", sw_pane), timeout=4.0))
            self.sb.tmux("send-keys", "-t", sw_pane, "M-w", check=False)
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", sw_pane, "#{pane_id}") == "", timeout=4.0))
        finally:
            self.sb.tmux("resize-window", "-u", "-t", "=plain-non-ide:", check=False)
            self.sb.tmux("kill-window", "-t", sw_pane, check=False)

        self.sb.run_cmd([ide_bin, "quit", "--force", "dyn-ws", "dyn-peer-ws"], env=down_env, check=True)

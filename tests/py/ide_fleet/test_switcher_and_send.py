"""Integration tests for server-down safety, zero-session switcher, preview, switch, send, and quit guard."""

from __future__ import annotations

import fcntl
import json
import os
import pty
import re
import shlex
import shutil
import struct
import subprocess
import termios
import time
import unittest

from ide_fleet.harness import (
    FleetSandbox,
    drain_pty,
    read_text,
    require_nvim,
    require_tmux,
    set_ctty,
    wait_until,
)


class TestServerDownAndZeroSession(unittest.TestCase):
    """Sections 1 and 1b: server-down errors and zero-session ide -s behavior."""

    sb: FleetSandbox

    @classmethod
    def setUpClass(cls) -> None:
        require_tmux()
        cls.sb = FleetSandbox()

    @classmethod
    def tearDownClass(cls) -> None:
        if hasattr(cls, "sb"):
            cls.sb.cleanup()

    def test_01_server_down_safety(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        r_plain0 = self.sb.run_cmd([ide_bin, "list", "--plain"], env=down_env, check=False)
        self.assertEqual(r_plain0.returncode, 0)
        self.assertEqual(r_plain0.stdout.strip(), "")

        r_json0 = self.sb.run_cmd([ide_bin, "list", "--json"], env=down_env, check=False)
        self.assertEqual(r_json0.returncode, 0)
        self.assertEqual(json.loads(r_json0.stdout), [])

        r_list0 = self.sb.run_cmd([ide_bin, "list"], env=down_env, check=False)
        self.assertEqual(r_list0.returncode, 0)
        self.assertIn("No active IDE sessions.", r_list0.stdout)

        r_sess0 = self.sb.run_cmd([ide_bin, "switch"], env=down_env, check=False)
        self.assertEqual(r_sess0.returncode, 0)
        self.assertIn("No active IDE sessions.", r_sess0.stdout)

        r_ref0 = self.sb.run_cmd([ide_bin, "refresh"], env=down_env, check=False)
        self.assertEqual(r_ref0.returncode, 0)
        self.assertIn("No active IDE sessions.", r_ref0.stdout)

        r_ref_missing0 = self.sb.run_cmd([ide_bin, "refresh", "missing-sess"], env=down_env, check=False)
        self.assertNotEqual(r_ref_missing0.returncode, 0)

        r_send_missing_mode = self.sb.run_cmd([ide_bin, "send"], env=down_env, check=False)
        self.assertNotEqual(r_send_missing_mode.returncode, 0)

        r_send_missing_sess = self.sb.run_cmd(
            [ide_bin, "send", "--text", "hi", "missing-sess"],
            env=down_env,
            check=False,
        )
        self.assertNotEqual(r_send_missing_sess.returncode, 0)

    def test_02_zero_session_switcher_behavior(self) -> None:
        self.sb.setup_boot_sessions()
        ide_bin = self.sb.ide_bin
        r_sess_non_tty = self.sb.run_cmd([ide_bin, "-s"], env={**self.sb.base_env, "TMUX": ""}, check=False)
        self.assertEqual(r_sess_non_tty.returncode, 0)
        self.assertIn("No active IDE sessions.", r_sess_non_tty.stdout)

        no_fzf_dir = os.path.join(self.sb.root, "no_fzf_bin")
        os.makedirs(no_fzf_dir, exist_ok=True)
        for tool_nm in ("bash", "python3", "tmux", "sh"):
            src_t = shutil.which(tool_nm)
            if src_t:
                os.symlink(src_t, os.path.join(no_fzf_dir, tool_nm))
        rc_no_fzf, out_no_fzf = self.sb.run_pty_cmd(
            [ide_bin, "-s"],
            {**self.sb.base_env, "IDE_STRICT_PATH": "1", "PATH": no_fzf_dir, "TMUX": "", "TMUX_PANE": ""},
        )
        self.assertEqual(rc_no_fzf, 0)
        self.assertIn("No active IDE sessions.", out_no_fzf)

        zero_esc_log = os.path.join(self.sb.root, "zero_esc_fzf.log")
        zero_esc_fzf = os.path.join(self.sb.root, "zero_esc_fzf.py")
        with open(zero_esc_fzf, "w", encoding="utf-8") as zef:
            zef.write(
                "#!/usr/bin/env python3\n"
                "import sys\n"
                f"with open({zero_esc_log!r}, 'a', encoding='utf-8') as f:\n"
                "    f.write(' '.join(sys.argv[1:]) + '\\n')\n"
                "sys.exit(130)\n"
            )
        os.chmod(zero_esc_fzf, 0o755)
        rc_zero_esc, _ = self.sb.run_pty_cmd(
            [ide_bin, "-s"],
            {**self.sb.base_env, "IDE_FZF_BIN": zero_esc_fzf, "TMUX": "", "TMUX_PANE": ""},
        )
        with open(zero_esc_log, encoding="utf-8") as fh:
            esc_invocations = fh.read().splitlines()
        self.assertEqual(rc_zero_esc, 0)
        self.assertEqual(len(esc_invocations), 1)
        self.assertIn("--prompt=Open IDE > ", esc_invocations[0])
        self.assertIn("Esc: cancel", esc_invocations[0])
        self.assertNotIn("back to sessions", esc_invocations[0])

        zero_ws_dir = os.path.join(self.sb.thome, "zero-boot-ws")
        os.makedirs(zero_ws_dir, exist_ok=True)
        stub_agy = os.path.join(self.sb.bin_dir, "agy")
        with open(stub_agy, "w", encoding="utf-8") as saf:
            saf.write("#!/bin/sh\nexec sleep 300\n")
        os.chmod(stub_agy, 0o755)
        zero_pick_fzf = os.path.join(self.sb.root, "zero_pick_fzf.py")
        with open(zero_pick_fzf, "w", encoding="utf-8") as zpf:
            zpf.write(
                "#!/usr/bin/env python3\n"
                "import sys\n"
                "lines = [l.rstrip('\\n') for l in sys.stdin if l.strip()]\n"
                "picked = next(l for l in lines if 'zero-boot-ws' in l)\n"
                "print(picked)\n"
            )
        os.chmod(zero_pick_fzf, 0o755)

        z_mfd, z_sfd = pty.openpty()
        fcntl.ioctl(z_mfd, termios.TIOCSWINSZ, struct.pack("HHHH", 40, 140, 0, 0))
        z_proc = subprocess.Popen(
            ["tmux", "attach-session", "-t", "=plain-non-ide"],
            stdin=z_sfd,
            stdout=z_sfd,
            stderr=z_sfd,
            env={**self.sb.base_env, "TMUX": "", "TMUX_PANE": ""},
            start_new_session=True,
            close_fds=True,
        )
        os.close(z_sfd)
        try:
            self.assertTrue(wait_until(lambda: bool(self.sb.tmux_out("list-clients", "-F", "#{client_name}").strip())))
            z_client = self.sb.tmux_out("list-clients", "-F", "#{client_name}").splitlines()[0].strip()
            z_tmux_env = self.sb.tmux_out("display-message", "-p", "-t", "=plain-non-ide:", "#{socket_path},#{pid},#{session_id}")
            r_zero_pop = self.sb.run_cmd(
                [ide_bin, "-s"],
                env={
                    **self.sb.base_env,
                    "IDE_CLIENT": z_client,
                    "IDE_FZF_BIN": zero_pick_fzf,
                    "TMUX": z_tmux_env,
                    "TMUX_PANE": "",
                },
                check=True,
            )
            self.assertEqual(r_zero_pop.returncode, 0)
            self.assertEqual(self.sb.tmux("has-session", "-t", "=zero-boot-ws", check=False).returncode, 0)
            self.assertTrue(
                wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", z_client, "#{session_name}") == "zero-boot-ws")
            )
            self.sb.tmux("switch-client", "-c", z_client, "-t", "=plain-non-ide", check=True)
            self.sb.run_cmd([ide_bin, "quit", "--force", "zero-boot-ws"], env={**self.sb.base_env, "TMUX": ""}, check=True)
            self.sb.tmux("detach-client", "-t", z_client, check=False)
        finally:
            try:
                z_proc.wait(timeout=2.0)
            except Exception:
                z_proc.kill()
                z_proc.wait(timeout=2.0)
            os.close(z_mfd)
            if os.path.exists(stub_agy):
                os.unlink(stub_agy)
            shutil.rmtree(zero_ws_dir, ignore_errors=True)


class TestWorkspaceSwitcherAndSend(unittest.TestCase):
    """Sections 2 through 7: fleet listing, preview, status click, switch, send, and quit guard."""

    sb: FleetSandbox
    ws_alpha: dict[str, str]
    ws_beta: dict[str, str]
    ws_gamma: dict[str, str]
    client_proc: subprocess.Popen[bytes]
    client_mfd: int
    client_name: str

    @classmethod
    def setUpClass(cls) -> None:
        require_tmux()
        cls.sb = FleetSandbox()
        cls.ws_alpha, cls.ws_beta, cls.ws_gamma, _ = cls.sb.setup_three_workspaces(bump_beta=True)
        cls.client_proc, cls.client_mfd, cls.client_name = cls.sb.attach_pty("alpha-ws")

    @classmethod
    def tearDownClass(cls) -> None:
        if hasattr(cls, "sb"):
            cls.sb.cleanup()

    def test_01_list_and_preview_and_park_exclusion(self) -> None:
        ide_bin = self.sb.ide_bin
        plain_lines = self.sb.run_cmd([ide_bin, "list", "--plain"], env=self.sb.sess_env("alpha-ws"), check=True).stdout.splitlines()
        self.assertEqual(plain_lines, ["alpha-ws", "beta-ws", "gamma-ws"])
        self.assertNotIn("plain-non-ide", plain_lines)
        self.assertNotIn("ai-alpha-ws", plain_lines)
        self.assertNotIn("agy-beta-ws", plain_lines)

        json_fleet = json.loads(self.sb.run_cmd([ide_bin, "list", "--json"], env=self.sb.sess_env("alpha-ws"), check=True).stdout)
        self.assertEqual([it["session"] for it in json_fleet], ["alpha-ws", "beta-ws", "gamma-ws"])
        self.assertEqual(json_fleet[0]["agent"], "claude")
        self.assertIs(json_fleet[0]["is_current"], True)
        self.assertEqual(json_fleet[0]["git_branch"], "feat/switcher")
        self.assertIs(json_fleet[0]["git_dirty"], True)
        self.assertEqual(json_fleet[1]["agent"], "codex")
        self.assertIs(json_fleet[1]["is_current"], False)
        self.assertEqual(json_fleet[1]["git_branch"], "main")
        self.assertIs(json_fleet[1]["git_dirty"], False)
        self.assertTrue(
            set(json_fleet[0].keys())
            >= {
                "session",
                "agent",
                "state",
                "state_label",
                "state_ts",
                "needs_attention",
                "attention_ts",
                "message",
                "workdir",
                "git_branch",
                "git_dirty",
                "git_detail",
                "git_pr_url",
                "worktree_root",
                "worktree_peers",
                "active_role",
                "attached",
                "is_current",
                "quit_error",
            }
        )

        list_out = self.sb.run_cmd([ide_bin, "list"], env=self.sb.sess_env("alpha-ws"), check=True).stdout
        list_lines = [ln for ln in list_out.splitlines() if ln.strip()]
        for col in ("SESSION", "AGENT", "STATE", "BRANCH", "WORKSPACE"):
            self.assertIn(col, list_lines[0])
        self.assertTrue(list_lines[1].startswith("* alpha-ws"))
        self.assertIn("claude", list_lines[1])
        self.assertIn("feat/switcher*", list_lines[1])
        self.assertIn("~/projects/alpha-ws", list_lines[1])
        self.assertIn("beta-ws", list_lines[2])
        self.assertIn("codex", list_lines[2])
        self.assertIn("main", list_lines[2])
        self.assertNotIn("main*", list_lines[2])
        self.assertIn("~/projects/beta-ws", list_lines[2])
        self.assertIn("gamma-ws", list_lines[3])
        self.assertIn("agy", list_lines[3])

        # Section 3: Live ANSI preview & _ide_park_* exclusion
        prev_alpha = self.sb.run_cmd(
            [ide_bin, "_internal", "session-preview", "alpha-ws"],
            env={**self.sb.sess_env("alpha-ws"), "NO_COLOR": ""},
            check=True,
        ).stdout
        self.assertIn("alpha-ws", prev_alpha)
        self.assertIn("claude", prev_alpha)
        self.assertIn("State:", prev_alpha)
        self.assertIn("feat/switcher (", prev_alpha)
        self.assertIn("\x1b[36mALPHA_AI_VIEWPORT_LINE", prev_alpha)

        self.sb.run_cmd([ide_bin, "_internal", "park", "ai", "beta-ws"], env=self.sb.sess_env("beta-ws", self.ws_beta["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_parked"), "1")
        prev_beta_parked = self.sb.run_cmd(
            [ide_bin, "_internal", "session-preview", "beta-ws"],
            env=self.sb.sess_env("alpha-ws"),
            check=True,
        ).stdout
        self.assertIn("BETA_EDITOR_VISIBLE_LINE", prev_beta_parked)
        self.assertNotIn("BETA_AI_READY", prev_beta_parked)

        prev_gamma = self.sb.run_cmd(
            [ide_bin, "_internal", "session-preview", "gamma-ws"],
            env={**self.sb.sess_env("alpha-ws"), "NO_COLOR": ""},
            check=True,
        ).stdout
        git_line_gamma = next((ln for ln in prev_gamma.splitlines() if "VCS      :" in ln), "")
        self.assertIn("not a repository", git_line_gamma)
        self.assertIn("38;2;88;110;117mnot a repository", git_line_gamma)
        prev_missing = self.sb.run_cmd(
            [ide_bin, "_internal", "session-preview", "no-such-ws"],
            env=self.sb.sess_env("alpha-ws"),
            check=True,
        ).stdout
        self.assertIn("Session is no longer active.", prev_missing)

    def test_02_status_click_and_switcher_popup(self) -> None:
        ide_bin = self.sb.ide_bin
        self.sb.run_cmd([ide_bin, "_internal", "focus", "editor", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        sleft_raw = self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:status-left}")
        wcur_raw = self.sb.tmux_out("display-message", "-p", "-t", self.ws_alpha["ed"], "#{E:window-status-current-format}")
        sleft_plain = re.sub(r"#\[[^\]]*\]", "", sleft_raw)
        wcur_plain = re.sub(r"#\[[^\]]*\]", "", wcur_raw)
        ed_col = len(sleft_plain) + wcur_plain.index("Editor") + 2
        sh_col = len(sleft_plain) + wcur_plain.index("Shell") + 2

        self.sb.run_cmd([ide_bin, "_internal", "status-click", str(sh_col), "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "term")
        self.sb.run_cmd([ide_bin, "_internal", "status-click", str(ed_col), "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["tm"]), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "editor")

        mock_fzf = os.path.join(self.sb.root, "mock-fzf.py")
        with open(mock_fzf, "w", encoding="utf-8") as fh:
            fh.write(
                "#!/usr/bin/env python3\n"
                "import os, sys\n"
                "lines = [l.rstrip('\\n') for l in sys.stdin if l.strip()]\n"
                "assert all('\\t' in l for l in lines), f'missing tab delimiter: {lines}'\n"
                "rc = int(os.environ.get('MOCK_FZF_EXIT', '0'))\n"
                "if rc != 0:\n"
                "    sys.exit(rc)\n"
                "target = os.environ.get('MOCK_FZF_TARGET', '')\n"
                "key = os.environ.get('MOCK_FZF_KEY', '')\n"
                "picked = next((l for l in lines if l.split('\\t', 1)[0] == target), lines[0])\n"
                "print(key)\n"
                "print(picked)\n"
            )
        os.chmod(mock_fzf, 0o755)

        r_abort = self.sb.run_cmd(
            [ide_bin, "switch", "alpha-ws"],
            env={
                **self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]),
                "IDE_NO_POPUP": "1",
                "IDE_FZF_BIN": mock_fzf,
                "MOCK_FZF_EXIT": "130",
                "IDE_CLIENT": self.client_name,
            },
            check=False,
        )
        self.assertEqual(r_abort.returncode, 0)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "alpha-ws")

        self.sb.run_cmd([ide_bin, "_internal", "focus", "editor", "gamma-ws"], env=self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]), check=True)
        self.sb.run_cmd(
            [ide_bin, "-s", "alpha-ws"],
            env={
                **self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]),
                "IDE_NO_POPUP": "1",
                "IDE_FZF_BIN": mock_fzf,
                "MOCK_FZF_KEY": "",
                "MOCK_FZF_TARGET": "gamma-ws",
                "IDE_CLIENT": self.client_name,
            },
            check=True,
        )
        drain_pty(self.client_mfd)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "gamma-ws")
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=gamma-ws:", "#{@ide_role}"), "editor")
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
        drain_pty(self.client_mfd)

        self.sb.run_cmd(
            [ide_bin, "-s", "alpha-ws"],
            env={
                **self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]),
                "IDE_NO_POPUP": "1",
                "IDE_FZF_BIN": mock_fzf,
                "MOCK_FZF_KEY": "ctrl-e",
                "MOCK_FZF_TARGET": "alpha-ws",
                "IDE_CLIENT": self.client_name,
            },
            check=True,
        )
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "editor")

        self.sb.run_cmd([ide_bin, "_internal", "park", "term", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_term_parked"), "1")
        self.sb.run_cmd(
            [ide_bin, "switch", "alpha-ws"],
            env={
                **self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]),
                "IDE_NO_POPUP": "1",
                "IDE_FZF_BIN": mock_fzf,
                "MOCK_FZF_KEY": "ctrl-t",
                "MOCK_FZF_TARGET": "alpha-ws",
                "IDE_CLIENT": self.client_name,
            },
            check=True,
        )
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=alpha-ws:", "@ide_term_parked"), "0")
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "term")
        self.sb.run_cmd(
            [ide_bin, "switch", "alpha-ws"],
            env={
                **self.sb.sess_env("alpha-ws", self.ws_alpha["tm"]),
                "IDE_NO_POPUP": "1",
                "IDE_FZF_BIN": mock_fzf,
                "MOCK_FZF_KEY": "ctrl-t",
                "MOCK_FZF_TARGET": "alpha-ws",
                "IDE_CLIENT": self.client_name,
            },
            check=True,
        )
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "term")

        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_parked"), "1")
        self.sb.tmux("set-environment", "-g", "IDE_FZF_BIN", mock_fzf, check=True)
        self.sb.tmux("set-environment", "-g", "MOCK_FZF_KEY", "ctrl-a", check=True)
        self.sb.tmux("set-environment", "-g", "MOCK_FZF_TARGET", "beta-ws", check=True)
        self.sb.run_cmd(
            [ide_bin, "switch", "alpha-ws"],
            env={
                **self.sb.sess_env("alpha-ws", self.ws_alpha["tm"]),
                "IDE_FZF_BIN": mock_fzf,
                "MOCK_FZF_KEY": "ctrl-a",
                "MOCK_FZF_TARGET": "beta-ws",
                "IDE_CLIENT": self.client_name,
            },
            check=True,
        )
        drain_pty(self.client_mfd)
        self.assertTrue(
            wait_until(lambda: (drain_pty(self.client_mfd) or self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}") == "beta-ws"))
        )
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=beta-ws:", "@ide_ai_parked"), "0")
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=beta-ws:", "#{@ide_role}"), "ai")

    def test_03_context_dispatch_send(self) -> None:
        ide_bin = self.sb.ide_bin
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
        self.sb.tmux("set-buffer", "SACRED_DEFAULT_BUFFER", check=True)
        recv_root = os.path.join(self.sb.root, "ai_recv_root.txt")
        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            self.ws_alpha["ai"],
            "-c",
            self.ws_alpha["dir"],
            f"/bin/sh -c 'stty -echo -icanon min 1 time 0; exec cat > {recv_root}'",
            check=True,
        )
        time.sleep(0.1)
        self.sb.run_cmd([ide_bin, "_internal", "focus", "editor", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)

        self.sb.run_cmd([ide_bin, "send", "--stdin", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), input_text="", check=True)
        self.sb.run_cmd([ide_bin, "send", "--text", "", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.sb.run_cmd([ide_bin, "send", "--ref", "   ", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "editor")

        mod_file = os.path.join(self.ws_alpha["dir"], "sub", "mod.py")
        self.sb.run_cmd([ide_bin, "send", "--ref", f"{mod_file}:10-20", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "ai")

        self.sb.run_cmd([ide_bin, "send", "--ref", f"{mod_file}:15-15", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)

        self.sb.run_cmd([ide_bin, "_internal", "focus", "editor", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.sb.run_cmd([ide_bin, "send", "--text", "[NOFOCUS]", "--no-focus", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", "=alpha-ws:", "#{@ide_role}"), "editor")

        self.sb.run_cmd([ide_bin, "send", "--stdin", "--no-focus", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), input_text="[STDIN_OK]", check=True)
        self.assertEqual(self.sb.tmux_out("show-buffer"), "SACRED_DEFAULT_BUFFER")
        self.assertNotIn("_ide_send_", self.sb.tmux_out("list-buffers"))

        self.sb.tmux("send-keys", "-t", self.ws_alpha["tm"], "echo COPY_MODE_PAYLOAD", "C-m", check=True)
        self.assertTrue(wait_until(lambda: "\nCOPY_MODE_PAYLOAD" in "\n" + self.sb.tmux_out("capture-pane", "-p", "-t", self.ws_alpha["tm"])))
        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
        self.sb.tmux("select-pane", "-t", self.ws_alpha["tm"], check=True)
        self.sb.tmux("copy-mode", "-t", self.ws_alpha["tm"], check=True)
        drain_pty(self.client_mfd)
        self.sb.tmux("send-keys", "-t", self.ws_alpha["tm"], "-X", "search-backward", "COPY_MODE_PAYLOAD", check=True)
        self.sb.tmux("send-keys", "-t", self.ws_alpha["tm"], "-X", "begin-selection", check=True)
        self.sb.tmux("send-keys", "-t", self.ws_alpha["tm"], "-X", "next-space-end", check=True)
        os.write(self.client_mfd, b"a")

        def root_recv_complete() -> bool:
            drain_pty(self.client_mfd)
            if not os.path.isfile(recv_root):
                return False
            with open(recv_root, encoding="utf-8", errors="replace") as rf:
                return "COPY_MODE_PAYLOAD" in rf.read()

        self.assertTrue(wait_until(root_recv_complete, timeout=3.0))
        with open(recv_root, encoding="utf-8", errors="replace") as rf:
            got_root = rf.read()
        clean_root = got_root.replace("\x1b[200~", "").replace("\x1b[201~", "")
        self.assertEqual(clean_root, "@sub/mod.py#L10-L20 @sub/mod.py#L15 [NOFOCUS][STDIN_OK]COPY_MODE_PAYLOAD")
        self.assertNotIn("_ide_send_", self.sb.tmux_out("list-buffers"))

        recv_sub = os.path.join(self.sb.root, "ai_recv_sub.txt")
        sub_dir = os.path.join(self.ws_alpha["dir"], "sub")
        self.sb.tmux("set-option", "-q", "-t", "=alpha-ws:", "@ide_workdir", sub_dir, check=True)
        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            self.ws_alpha["ai"],
            "-c",
            sub_dir,
            f"/bin/sh -c 'stty -echo -icanon min 1 time 0; exec cat > {recv_sub}'",
            check=True,
        )
        time.sleep(0.1)
        readme_file = os.path.join(self.ws_alpha["dir"], "README.md")
        ext_file = os.path.join(self.sb.root, "outside-ws.txt")
        with open(ext_file, "w", encoding="utf-8") as fh:
            fh.write("ext\n")
        ext_real = os.path.realpath(ext_file)
        self.sb.run_cmd([ide_bin, "send", "--ref", f"{mod_file}:7", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.sb.run_cmd([ide_bin, "send", "--ref", f"{readme_file}:1-3", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.sb.run_cmd([ide_bin, "send", "--ref", f"{ext_file}:4", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), check=True)
        self.assertTrue(
            wait_until(
                lambda: os.path.isfile(recv_sub) and ext_real in read_text(recv_sub)
            )
        )
        with open(recv_sub, encoding="utf-8") as rf:
            clean_sub = rf.read().replace("\x1b[200~", "").replace("\x1b[201~", "")
        self.assertEqual(clean_sub, f"@mod.py#L7 @../README.md#L1-L3 @{ext_real}#L4 ")

    def test_04_multiclient_isolation_and_edge_sends(self) -> None:
        ide_bin = self.sb.ide_bin
        mock_fzf = os.path.join(self.sb.root, "mock-fzf.py")
        popup_env_log = os.path.join(self.sb.root, "popup_env.txt")
        with open(mock_fzf, "w", encoding="utf-8") as fh:
            fh.write(
                "#!/usr/bin/env python3\n"
                "import os, sys\n"
                f"with open({popup_env_log!r}, 'w', encoding='utf-8') as out:\n"
                "    out.write(os.environ.get('IDE_CLIENT', '') + '\\t' + os.environ.get('FZF_DEFAULT_OPTS', '') + '\\t' + ' '.join(sys.argv[1:]))\n"
                "lines = [l.rstrip('\\n') for l in sys.stdin if l.strip()]\n"
                "target = os.environ.get('MOCK_FZF_TARGET', '')\n"
                "key = os.environ.get('MOCK_FZF_KEY', '')\n"
                "picked = next((l for l in lines if l.split('\\t', 1)[0] == target), lines[0])\n"
                "print(key)\n"
                "print(picked)\n"
            )
        os.chmod(mock_fzf, 0o755)

        self.sb.tmux("switch-client", "-c", self.client_name, "-t", "=alpha-ws", check=True)
        drain_pty(self.client_mfd)
        _, client2_mfd, client2_name = self.sb.attach_pty("alpha-ws")

        def drain_both() -> None:
            drain_pty(self.client_mfd)
            drain_pty(client2_mfd)

        self.sb.tmux("set-environment", "-g", "IDE_FZF_BIN", mock_fzf, check=True)
        self.sb.tmux("set-environment", "-g", "MOCK_FZF_KEY", "", check=True)
        self.sb.tmux("set-environment", "-g", "MOCK_FZF_TARGET", "beta-ws", check=True)
        if os.path.exists(popup_env_log):
            os.unlink(popup_env_log)
        os.write(client2_mfd, b"\x1bw")
        self.assertTrue(
            wait_until(lambda: (drain_both() or self.sb.tmux_out("display-message", "-p", "-t", client2_name, "#{session_name}") == "beta-ws"))
        )
        time.sleep(0.2)
        drain_both()
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "alpha-ws")
        with open(popup_env_log, encoding="utf-8") as fh:
            recorded_env = fh.read()
        rec_client, rec_default_fzf, _ = recorded_env.split("\t", 2)
        self.assertEqual(rec_client, client2_name)
        self.assertNotIn("#{", recorded_env)
        self.assertIn("spinner:#859900", rec_default_fzf)
        self.assertIn("prompt:#B58900", rec_default_fzf)

        self.sb.tmux("switch-client", "-c", client2_name, "-t", "=plain-non-ide", check=True)
        time.sleep(0.1)
        drain_both()
        self.sb.tmux("set-environment", "-g", "MOCK_FZF_TARGET", "gamma-ws", check=True)
        os.write(client2_mfd, b"\x1bw")
        self.assertTrue(
            wait_until(lambda: (drain_both() or self.sb.tmux_out("display-message", "-p", "-t", client2_name, "#{session_name}") == "gamma-ws"))
        )
        time.sleep(0.2)
        drain_both()
        self.assertEqual(self.sb.tmux_out("display-message", "-p", "-t", self.client_name, "#{session_name}"), "alpha-ws")

        hs_cfg_dir = os.path.join(self.sb.thome, ".config", "home-settings")
        os.makedirs(hs_cfg_dir, exist_ok=True)
        theme_env_file = os.path.join(hs_cfg_dir, "theme-env.sh")
        with open(theme_env_file, "w", encoding="utf-8") as tf:
            tf.write("export FZF_DEFAULT_OPTS='--color=bg+:#313244,bg:#1E1E2E,spinner:#A6E3A1 --prompt='\\''WS> '\\'' --border=rounded'\n")
        self.sb.tmux("set-environment", "-g", "MOCK_FZF_TARGET", "beta-ws", check=True)
        self.sb.run_cmd(
            ["./.local/bin/ide", "-s", "gamma-ws"],
            env={
                **self.sb.sess_env("gamma-ws", self.ws_gamma["ed"]),
                "FZF_DEFAULT_OPTS": "--color=bg+:#000000",
                "IDE_FZF_BIN": mock_fzf,
                "MOCK_FZF_KEY": "",
                "MOCK_FZF_TARGET": "beta-ws",
                "IDE_CLIENT": client2_name,
            },
            cwd=self.sb.thome,
            check=True,
        )
        self.assertTrue(
            wait_until(lambda: (drain_both() or self.sb.tmux_out("display-message", "-p", "-t", client2_name, "#{session_name}") == "beta-ws"))
        )
        with open(popup_env_log, encoding="utf-8") as fh:
            _, rel_fzf_opts, rel_fzf_args = fh.read().split("\t", 2)
        os.unlink(theme_env_file)
        self.assertIn("--color=bg+:#313244", rel_fzf_opts)
        self.assertIn("--prompt='WS> '", rel_fzf_opts)
        self.assertNotIn("#000000", rel_fzf_opts)
        self.assertTrue(os.path.abspath(ide_bin) in rel_fzf_args or os.path.realpath(ide_bin) in rel_fzf_args)
        self.assertIn("--multi", rel_fzf_args)
        self.assertIn("quit {+1}", rel_fzf_args)
        for token in (
            "--border=rounded",
            "--border-label-pos=bottom",
            "--border-label= Enter: switch · Alt+l: AI · F1: help · Alt+w: close ",
            "--color=label:#586E75",
            "border:#586E75,separator:#586E75",
            "spinner:#2AA198",
            "--bind=f12:refresh-preview",
            "--bind=f5:",
            "--bind=f1:execute(",
            "--bind=alt-?:execute(",
        ):
            self.assertIn(token, rel_fzf_args)
        self.assertNotIn("--header=", rel_fzf_args)

        beta_max_ts = max(
            (
                int(x)
                for x in self.sb.tmux_out("display-message", "-p", "-t", "=beta-ws:", "#{session_activity} #{session_last_attached} #{window_activity}").split()
                if x.isdigit()
            ),
            default=int(time.time()),
        )
        while int(time.time()) <= beta_max_ts:
            time.sleep(0.05)
        self.sb.tmux("switch-client", "-c", client2_name, "-t", "=gamma-ws", check=True)
        drain_both()
        recency_after_switch = self.sb.run_cmd([ide_bin, "list", "--plain"], env=self.sb.sess_env("alpha-ws"), check=True).stdout.splitlines()
        self.assertEqual(recency_after_switch, ["alpha-ws", "gamma-ws", "beta-ws"])

        ws_killme = self.sb.make_ws("killme-ws", ai_cmd="sleep 300")
        self.sb.tmux("switch-client", "-c", client2_name, "-t", "=killme-ws", check=True)
        drain_both()
        self.sb.run_cmd(
            [ide_bin, "quit", "killme-ws"],
            env={**self.sb.sess_env("killme-ws", ws_killme["ed"]), "IDE_IN_POPUP": "1", "IDE_CLIENT": client2_name},
            check=True,
        )
        drain_both()
        surviving_sess = self.sb.tmux_out("display-message", "-p", "-t", client2_name, "#{session_name}")
        self.assertIn(surviving_sess, ("alpha-ws", "beta-ws", "gamma-ws"))
        reloaded_rows = self.sb.run_cmd(
            [ide_bin, "_internal", "sessions-lines", "killme-ws"],
            env={**self.sb.base_env, "IDE_IN_POPUP": "1", "IDE_CLIENT": client2_name},
            check=True,
        ).stdout.splitlines()
        self.assertTrue(reloaded_rows)
        self.assertEqual(reloaded_rows[0].split("\t", 1)[0], surviving_sess)
        self.assertIn("▸", reloaded_rows[0])

        self.sb.tmux("set-option", "-q", "-t", "=alpha-ws:", "@ide_workdir", self.ws_alpha["dir"], check=True)
        hash_file = os.path.join(self.ws_alpha["dir"], "sub", "issue#12")
        with open(hash_file, "w", encoding="utf-8") as fh:
            fh.write("tracked\n")
        recv_edge = os.path.join(self.sb.root, "ai_recv_edge.txt")
        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            self.ws_alpha["ai"],
            "-c",
            self.ws_alpha["dir"],
            f"/bin/sh -c 'stty -echo -icanon min 1 time 0; exec cat > {recv_edge}'",
            check=True,
        )
        time.sleep(0.1)
        self.sb.run_cmd([ide_bin, "send", "--no-focus", "--ref=sub/mod.py:4-4", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), cwd=self.sb.root, check=True)
        self.sb.run_cmd([ide_bin, "send", "--ref", "sub/issue#12", "--no-focus", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), cwd=self.sb.root, check=True)
        self.sb.run_cmd([ide_bin, "send", "--no-focus", "--text", "- leading-dash ", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), cwd=self.sb.root, check=True)
        self.sb.run_cmd([ide_bin, "send", "--no-focus", "--", "--literal-end", "alpha-ws"], env=self.sb.sess_env("alpha-ws", self.ws_alpha["ed"]), cwd=self.sb.root, check=True)
        self.assertTrue(
            wait_until(lambda: os.path.isfile(recv_edge) and "--literal-end" in read_text(recv_edge))
        )
        with open(recv_edge, encoding="utf-8") as fh:
            clean_edge = fh.read().replace("\x1b[200~", "").replace("\x1b[201~", "")
        self.assertEqual(clean_edge, "@sub/mod.py#L4 @sub/issue#12 - leading-dash --literal-end")

    def test_05_quit_unsaved_buffer_guard(self) -> None:
        require_nvim()
        ide_bin = self.sb.ide_bin
        ws_dirty = self.sb.make_ws("dirty-ws", ai_cmd="sleep 300")
        self.sb.make_ws("clean-sib-ws", ai_cmd="sleep 300")
        dirty_sock = self.sb.tmux_out("show-options", "-qv", "-t", "=dirty-ws:", "@ide_socket")
        dirty_file = os.path.join(ws_dirty["dir"], "unsaved.txt")
        self.sb.tmux(
            "respawn-pane",
            "-k",
            "-t",
            ws_dirty["ed"],
            "-c",
            ws_dirty["dir"],
            f"nvim --headless -u NONE -i NONE --listen {shlex.quote(dirty_sock)} -c {shlex.quote('edit ' + dirty_file)} -c \"call setline(1, 'dirty')\"",
            check=True,
        )
        self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(dirty_sock, "&modified", "1")))
        r_dirty_quit = self.sb.run_cmd([ide_bin, "quit", "dirty-ws", "clean-sib-ws"], env={**self.sb.base_env, "TMUX": ""}, check=False)
        self.assertNotEqual(r_dirty_quit.returncode, 0)
        self.assertEqual(self.sb.tmux("has-session", "-t", "=dirty-ws", check=False).returncode, 0)
        self.assertNotEqual(self.sb.tmux("has-session", "-t", "=clean-sib-ws", check=False).returncode, 0)
        self.sb.run_cmd([ide_bin, "quit", "--force", "dirty-ws"], env={**self.sb.base_env, "TMUX": ""}, check=True)
        self.assertNotEqual(self.sb.tmux("has-session", "-t", "=dirty-ws", check=False).returncode, 0)

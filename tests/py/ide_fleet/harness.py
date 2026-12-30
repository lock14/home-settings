"""Shared hermetic sandbox harness for bin/ide fleet integration tests."""

from __future__ import annotations

import fcntl
import os
from pathlib import Path
import pty
import select
import shlex
import shutil
import struct
import subprocess
import sys
import tempfile
import termios
import time
from typing import Callable, Optional, TypeVar
import unittest

T = TypeVar("T")

REPO_ROOT = Path(__file__).resolve().parents[3]
IDE_SRC = str(REPO_ROOT / "bin" / "ide")
IDE_BIN_BUILT = str(REPO_ROOT / ".build" / "ide")
TMUX_CONF_SRC = str(REPO_ROOT / "dotfiles" / ".tmux.conf")


def require_tmux() -> str:
    """Return tmux path or skip test when tmux is absent."""
    tmux_path = shutil.which("tmux")
    if not tmux_path:
        raise unittest.SkipTest("tmux not installed")
    return tmux_path


def require_nvim() -> str:
    """Return nvim path or skip test when nvim is absent."""
    nvim_path = shutil.which("nvim")
    if not nvim_path:
        raise unittest.SkipTest("nvim not installed")
    return nvim_path


def read_text(path: str) -> str:
    """Read UTF-8 file contents cleanly without leaving open file handles."""
    with open(path, encoding="utf-8", errors="replace") as fh:
        return fh.read()


def wait_until(pred: Callable[[], T], timeout: float = 6.0, step: float = 0.03) -> T:
    """Poll predicate until truthy or timeout expires."""
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        val = pred()
        if val:
            return val
        time.sleep(step)
    return pred()


def set_ctty(sfd: int) -> None:
    """Become session leader and attach controlling TTY in child PTY process."""
    os.setsid()
    for tty_fd in (sfd, 0, 1):
        try:
            fcntl.ioctl(tty_fd, termios.TIOCSCTTY, 0)
            break
        except OSError:
            pass


def drain_pty(mfd: int) -> None:
    """Drain any buffered non-blocking bytes from a PTY master fd."""
    while True:
        ready, _, _ = select.select([mfd], [], [], 0)
        if not ready:
            break
        try:
            if not os.read(mfd, 8192):
                break
        except OSError:
            break


class FleetSandbox:
    """Isolated HOME + TMUX_TMPDIR sandbox for testing bin/ide without touching host tmux."""

    def __init__(self) -> None:
        short_tmp = "/tmp" if os.path.isdir("/tmp") else None
        self.root = tempfile.mkdtemp(prefix="ide-fleet-root.", dir=short_tmp)
        self.tmux_tmp = tempfile.mkdtemp(prefix="ide-tmux.", dir=short_tmp)
        self.thome = os.path.join(self.root, "home")
        self.xdg_cfg = os.path.join(self.thome, ".config")
        self.xdg_cache = os.path.join(self.thome, ".cache")
        self.xdg_run = os.path.join(self.tmux_tmp, "run")
        self.bin_dir = os.path.join(self.thome, ".local", "bin")
        for d in (self.thome, self.tmux_tmp, self.xdg_cfg, self.xdg_cache, self.xdg_run, self.bin_dir):
            os.makedirs(d, mode=0o700, exist_ok=True)

        self.ide_bin = os.path.join(self.bin_dir, "ide")
        os.symlink(IDE_SRC, self.ide_bin)
        os.symlink(TMUX_CONF_SRC, os.path.join(self.thome, ".tmux.conf"))

        clean_path = f"{self.bin_dir}:{os.environ.get('PATH', '/usr/bin:/bin')}"
        raw_lang = os.environ.get("LANG", "")
        utf8_lang = (
            raw_lang
            if ("UTF-8" in raw_lang.upper() or "UTF8" in raw_lang.upper())
            else ("en_US.UTF-8" if sys.platform == "darwin" else "C.UTF-8")
        )
        self.base_env: dict[str, str] = {
            "HOME": self.thome,
            "PATH": clean_path,
            "TMUX_TMPDIR": self.tmux_tmp,
            "XDG_CONFIG_HOME": self.xdg_cfg,
            "XDG_CACHE_HOME": self.xdg_cache,
            "XDG_RUNTIME_DIR": self.xdg_run,
            "IDE_NEW_SOURCE_DIR": self.thome,
            "_ZO_DATA_DIR": os.path.join(self.thome, "zoxide"),
            "TERM": "xterm-256color",
            "LANG": utf8_lang,
        }
        if os.environ.get("GORACE"):
            self.base_env["GORACE"] = os.environ["GORACE"]
        self._clients: list[tuple[subprocess.Popen[bytes], int]] = []

    def run_cmd(
        self,
        args: list[str],
        env: Optional[dict[str, str]] = None,
        input_text: Optional[str] = None,
        check: bool = True,
        cwd: Optional[str] = None,
        timeout: Optional[float] = None,
    ) -> subprocess.CompletedProcess[str]:
        """Run a command inside the sandbox environment."""
        e = dict(self.base_env if env is None else env)
        res = subprocess.run(
            args,
            input=input_text,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            env=e,
            cwd=self.thome if cwd is None else cwd,
            timeout=timeout,
            check=False,
        )
        if check and res.returncode != 0:
            diag = ""
            if args[:2] == ["tmux", "switch-client"]:
                cl_diag = subprocess.run(
                    ["tmux", "list-clients", "-F", "#{client_name} sess=#{session_name} flags=#{client_flags}"],
                    env={**self.base_env, "TMUX": "", "TMUX_PANE": ""},
                    capture_output=True,
                    text=True,
                    check=False,
                ).stdout
                s_diag = subprocess.run(
                    ["tmux", "list-sessions", "-F", "#{session_name} att=#{session_attached}"],
                    env={**self.base_env, "TMUX": "", "TMUX_PANE": ""},
                    capture_output=True,
                    text=True,
                    check=False,
                ).stdout
                diag = f" | clients={cl_diag!r} sessions={s_diag!r}"
            raise RuntimeError(
                f"Command {args} failed rc={res.returncode} stderr={res.stderr!r} stdout={res.stdout!r}{diag}"
            )
        return res

    def tmux(self, *args: str, check: bool = False) -> subprocess.CompletedProcess[str]:
        """Run tmux against the isolated TMUX_TMPDIR server."""
        return self.run_cmd(
            ["tmux", *args],
            env={**self.base_env, "TMUX": "", "TMUX_PANE": ""},
            check=check,
        )

    def tmux_out(self, *args: str) -> str:
        """Run tmux against the isolated server and return stripped stdout on success."""
        res = self.tmux(*args, check=False)
        return res.stdout.rstrip("\n") if res.returncode == 0 else ""

    def sess_env(self, sess: str, pane: str = "") -> dict[str, str]:
        """Build child env matching a tmux pane inside the given session."""
        meta = self.tmux_out("display-message", "-p", "-t", f"={sess}:", "#{socket_path},#{pid},#{session_id}\t#{pane_id}")
        t_env, p_id = meta.split("\t")
        return {**self.base_env, "TMUX": t_env, "TMUX_PANE": pane or p_id, "IDE_SESSION": sess}

    def nvim_expr_eq(self, sock: str, expr: str, expected: str) -> bool:
        """Return True when headless Neovim RPC evaluates expr == expected."""
        if not os.path.exists(sock):
            return False
        try:
            res = subprocess.run(
                ["nvim", "--headless", "--server", sock, "--remote-expr", expr],
                env=self.base_env,
                text=True,
                capture_output=True,
                timeout=2,
                check=False,
            )
            return res.returncode == 0 and res.stdout.strip() == expected
        except Exception:
            return False

    def run_pty_cmd(
        self,
        argv: list[str],
        env_dict: dict[str, str],
        timeout_s: float = 6.0,
    ) -> tuple[int, str]:
        """Execute argv inside an attached PTY and capture decoded output."""
        m_fd, s_fd = pty.openpty()
        winsz = struct.pack("HHHH", 40, 140, 0, 0)
        for fd in (s_fd, m_fd):
            try:
                fcntl.ioctl(fd, termios.TIOCSWINSZ, winsz)
            except OSError:
                pass

        proc = subprocess.Popen(
            argv,
            stdin=s_fd,
            stdout=s_fd,
            stderr=s_fd,
            env=env_dict,
            cwd=self.thome,
            preexec_fn=lambda fd=s_fd: set_ctty(fd),
            close_fds=True,
        )
        os.close(s_fd)
        buf = bytearray()
        rc_out = -1
        try:
            deadline = time.monotonic() + timeout_s
            while time.monotonic() < deadline:
                r_ready, _, _ = select.select([m_fd], [], [], 0.05)
                if r_ready:
                    try:
                        chunk = os.read(m_fd, 8192)
                        if chunk:
                            buf.extend(chunk)
                            if b"\x1b[6n" in chunk:
                                os.write(m_fd, b"\x1b[1;1R")
                            if b"\x1b[5n" in chunk:
                                os.write(m_fd, b"\x1b[0n")
                    except OSError:
                        break
                if proc.poll() is not None:
                    while True:
                        r_rem, _, _ = select.select([m_fd], [], [], 0.02)
                        if not r_rem:
                            break
                        try:
                            chunk = os.read(m_fd, 8192)
                            if not chunk:
                                break
                            buf.extend(chunk)
                        except OSError:
                            break
                    break
            rc_out = proc.wait(timeout=2.0)
        finally:
            if proc.poll() is None:
                try:
                    proc.kill()
                    proc.wait(timeout=2.0)
                except Exception:
                    pass
            try:
                os.close(m_fd)
            except OSError:
                pass
        return rc_out, buf.decode("utf-8", errors="replace")

    def attach_pty(self, sess: str, cols: int = 160, rows: int = 48) -> tuple[subprocess.Popen[bytes], int, str]:
        """Attach a real PTY tmux client to sess and return (proc, mfd, client_name)."""
        existing = {
            c.strip()
            for c in self.tmux_out("list-clients", "-t", f"={sess}", "-F", "#{client_name}").splitlines()
            if c.strip()
        }
        mfd, sfd = pty.openpty()
        fcntl.ioctl(sfd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        proc = subprocess.Popen(
            ["tmux", "attach-session", "-t", f"={sess}"],
            stdin=sfd,
            stdout=sfd,
            stderr=sfd,
            env={**self.base_env, "TMUX": "", "TMUX_PANE": ""},
            close_fds=True,
            preexec_fn=lambda fd=sfd: set_ctty(fd),
        )
        os.close(sfd)
        self._clients.append((proc, mfd))
        client_name = wait_until(
            lambda: (
                drain_pty(mfd)
                or next(
                    (
                        c.strip()
                        for c in self.tmux_out("list-clients", "-t", f"={sess}", "-F", "#{client_name}").splitlines()
                        if c.strip() and c.strip() not in existing
                    ),
                    "",
                )
            )
        )
        if not client_name:
            raise AssertionError(f"failed to attach PTY tmux client to {sess}")
        return proc, mfd, client_name

    def setup_boot_sessions(self) -> None:
        """Start isolated tmux server with plain + ai-*/agy-* popup sessions."""
        self.tmux("-f", os.path.join(self.thome, ".tmux.conf"), "new-session", "-d", "-s", "plain-non-ide", "-x", "160", "-y", "48", "exec sleep 300", check=True)
        self.tmux("new-session", "-d", "-s", "ai-alpha-ws", "-x", "120", "-y", "40", "exec sleep 300", check=True)
        self.tmux("new-session", "-d", "-s", "agy-beta-ws", "-x", "120", "-y", "40", "exec sleep 300", check=True)
        self.tmux("set-option", "-q", "-t", "=ai-alpha-ws:", "@ide_session", "ai-alpha-ws", check=True)
        self.tmux("set-option", "-q", "-t", "=agy-beta-ws:", "@ide_session", "agy-beta-ws", check=True)

    def make_ws(
        self,
        name: str,
        ai_cmd: str = "exec sleep 300",
        ed_cmd: str = "exec sleep 300",
        ai_cli: str = "agy",
        git_branch: str = "",
        git_dirty: bool = False,
        in_home: bool = False,
    ) -> dict[str, str]:
        """Create a detached 3-pane IDE session matching bin/ide tmux metadata."""
        ws_parent = os.path.join(self.thome, "projects") if in_home else os.path.join(self.root, "ws")
        ws_dir = os.path.join(ws_parent, name)
        os.makedirs(os.path.join(ws_dir, "sub"), exist_ok=True)
        with open(os.path.join(ws_dir, "README.md"), "w", encoding="utf-8") as fh:
            fh.write(f"# {name}\nline2\nline3\n")
        with open(os.path.join(ws_dir, "sub", "mod.py"), "w", encoding="utf-8") as fh:
            fh.write("\n".join(f"line_{i}" for i in range(1, 25)) + "\n")
        if git_branch:
            self.run_cmd(["git", "-C", ws_dir, "init", "-q", "-b", git_branch], check=True)
            self.run_cmd(["git", "-C", ws_dir, "config", "user.email", "test@example.com"], check=True)
            self.run_cmd(["git", "-C", ws_dir, "config", "user.name", "Test User"], check=True)
            self.run_cmd(["git", "-C", ws_dir, "add", "."], check=True)
            self.run_cmd(["git", "-C", ws_dir, "commit", "-q", "-m", "init"], check=True)
            if git_dirty:
                with open(os.path.join(ws_dir, "README.md"), "a", encoding="utf-8") as fh:
                    fh.write("dirty\n")

        sock_path = os.path.join(self.xdg_run, f"nvim-ide-{name}.sock")
        env_flags = [
            "-e", f"IDE_SESSION={name}",
            "-e", f"IDE_AI_CLI={ai_cli}",
            "-e", f"NVIM_IDE_SOCKET={sock_path}",
            "-e", f"IDE_INITIAL_ROOT={ws_dir}",
        ]
        ai_shell = "/bin/sh" if ai_cmd == "exec /bin/sh" else f"/bin/sh -c {shlex.quote(ai_cmd + '; :')}"
        ed_shell = "exec sleep 300" if ed_cmd == "exec sleep 300" else f"/bin/sh -c {shlex.quote(ed_cmd + '; :')}"
        init = self.tmux_out(
            "new-session", "-d", "-P", "-F", "#{pane_id}\t#{window_id}",
            "-s", name, "-n", "ide", "-c", ws_dir, "-x", "160", "-y", "48",
            *env_flags, ai_shell,
        )
        p_ai, m_win = init.split("\t")
        p_ed = self.tmux_out("split-window", "-h", "-P", "-F", "#{pane_id}", "-t", p_ai, "-l", "50%", "-c", ws_dir, *env_flags, ed_shell)
        p_tm = self.tmux_out("split-window", "-f", "-v", "-P", "-F", "#{pane_id}", "-t", m_win, "-l", "25%", "-c", ws_dir, *env_flags, "exec /bin/sh")
        self.tmux(
            "set-option", "-w", "-t", m_win, "automatic-rename", "off", ";",
            "set-option", "-w", "-t", m_win, "allow-rename", "off", ";",
            "set-option", "-p", "-t", p_ai, "@ide_role", "ai", ";",
            "set-option", "-p", "-t", p_ed, "@ide_role", "editor", ";",
            "set-option", "-p", "-t", p_tm, "@ide_role", "term", ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_session", name, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_ai_cli", ai_cli, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_socket", sock_path, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_initial_root", ws_dir, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_workdir", ws_dir, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_main_win", m_win, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_ai_pane", p_ai, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_editor_pane", p_ed, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_term_pane", p_tm, ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_layout_mode", "3pane", ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_ai_parked", "0", ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_ed_parked", "0", ";",
            "set-option", "-q", "-t", f"={name}:", "@ide_term_parked", "0", ";",
            "set-environment", "-t", f"={name}", "IDE_SESSION", name, ";",
            "select-pane", "-t", p_ai,
            check=True,
        )
        return {"dir": ws_dir, "win": m_win, "ai": p_ai, "ed": p_ed, "tm": p_tm}

    def setup_three_workspaces(self, bump_beta: bool = False) -> tuple[dict[str, str], dict[str, str], dict[str, str], int]:
        """Create alpha-ws, beta-ws, gamma-ws and optionally bump beta-ws activity."""
        self.setup_boot_sessions()
        ws_alpha = self.make_ws(
            "alpha-ws",
            ai_cmd="printf '\\033[36mALPHA_AI_VIEWPORT_LINE\\033[0m\\n'; sleep 300",
            ed_cmd="printf 'ALPHA_EDITOR_VIEWPORT_LINE\\n'; sleep 300",
            ai_cli="claude",
            git_branch="feat/switcher",
            git_dirty=True,
            in_home=True,
        )
        ws_beta = self.make_ws(
            "beta-ws",
            ai_cmd="printf 'BETA_AI_READY\\n'; sleep 300",
            ed_cmd="printf 'BETA_EDITOR_VISIBLE_LINE\\n'; sleep 300",
            ai_cli="codex",
            git_branch="main",
            git_dirty=False,
            in_home=True,
        )
        ws_gamma = self.make_ws(
            "gamma-ws",
            ai_cmd="printf 'GAMMA_SHELL_VIEW\\n'; sleep 300",
            ai_cli="agy",
            git_branch="",
            in_home=False,
        )
        ready = wait_until(
            lambda: "ALPHA_AI_VIEWPORT_LINE" in self.tmux_out("capture-pane", "-p", "-t", ws_alpha["ai"])
            and "BETA_EDITOR_VISIBLE_LINE" in self.tmux_out("capture-pane", "-p", "-t", ws_beta["ed"])
            and "GAMMA_SHELL_VIEW" in self.tmux_out("capture-pane", "-p", "-t", ws_gamma["ai"]),
            timeout=5.0,
        )
        if not ready:
            raise AssertionError("timed out waiting for workspace pane viewports")

        gamma_ts = max(
            (int(x) for x in self.tmux_out("display-message", "-p", "-t", "=gamma-ws:", "#{session_activity} #{window_activity}").split() if x.isdigit()),
            default=int(time.time()),
        )
        if bump_beta:
            while int(time.time()) <= gamma_ts:
                time.sleep(0.05)
            self.tmux("send-keys", "-t", ws_beta["tm"], "echo activity_bump", "C-m", check=True)
            bumped = wait_until(
                lambda: "activity_bump" in self.tmux_out("capture-pane", "-p", "-t", ws_beta["tm"])
                and int(self.tmux_out("display-message", "-p", "-t", "=beta-ws:", "#{window_activity}") or "0") > gamma_ts
            )
            if not bumped:
                raise AssertionError("timed out bumping beta-ws activity")
        return ws_alpha, ws_beta, ws_gamma, gamma_ts

    def cleanup(self) -> None:
        """Close PTY clients, quit sandbox Neovim servers, kill isolated tmux server, remove temp dirs."""
        for proc, mfd in self._clients:
            try:
                os.close(mfd)
            except OSError:
                pass
            try:
                proc.terminate()
                proc.wait(timeout=2.0)
            except Exception:
                try:
                    proc.kill()
                    proc.wait(timeout=1.0)
                except Exception:
                    pass
        self._clients.clear()

        try:
            if os.path.isdir(self.xdg_run) and shutil.which("nvim"):
                for fn in os.listdir(self.xdg_run):
                    if fn.endswith(".sock"):
                        sp = os.path.join(self.xdg_run, fn)
                        subprocess.run(
                            ["nvim", "--headless", "--server", sp, "--remote-send", "<C-\\><C-n><Cmd>qall!<CR>"],
                            env=self.base_env,
                            stdout=subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL,
                            timeout=2,
                            check=False,
                        )
        except Exception:
            pass

        try:
            sock_cleanup = os.path.join(self.tmux_tmp, f"tmux-{os.getuid()}", "default")
            subprocess.run(
                ["tmux", "-S", sock_cleanup, "kill-server"],
                env={**self.base_env, "TMUX": "", "TMUX_PANE": ""},
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                check=False,
            )
        except Exception:
            pass

        shutil.rmtree(self.tmux_tmp, ignore_errors=True)
        shutil.rmtree(self.root, ignore_errors=True)

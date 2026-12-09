"""Integration tests for @ide_socket self-healing and strict Editor-pane isolation."""

from __future__ import annotations

import glob
import hashlib
import json
import os
import shlex
import shutil
import socket
import subprocess
import time
import unittest

from ide_fleet.harness import (
    FleetSandbox,
    REPO_ROOT,
    read_text,
    require_nvim,
    require_tmux,
    wait_until,
)


def _has_valid_plugin_dir(pdir: str) -> bool:
    git_p = os.path.join(pdir, ".git")
    if os.path.isdir(git_p):
        return os.path.isfile(os.path.join(git_p, "HEAD"))
    return os.path.isfile(git_p)


def _pane_tree_pids(root_pid_str: str) -> list[int]:
    if not root_pid_str or not root_pid_str.isdigit():
        return []
    root_pid = int(root_pid_str)
    ps_out = subprocess.run(
        ["ps", "-eo", "pid=,ppid="],
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
        text=True,
        check=False,
    ).stdout
    children: dict[int, list[int]] = {}
    for ln in ps_out.splitlines():
        parts = ln.split()
        if len(parts) >= 2 and parts[0].isdigit() and parts[1].isdigit():
            children.setdefault(int(parts[1]), []).append(int(parts[0]))
    order: list[int] = []
    queue = [root_pid]
    seen = {root_pid}
    while queue:
        cur = queue.pop(0)
        order.append(cur)
        for ch in children.get(cur, ()):
            if ch not in seen:
                seen.add(ch)
                queue.append(ch)
    return order


class TestSocketSelfHeal(unittest.TestCase):
    """Section 10 items 1-6: @ide_socket self-healing, nested/split isolation, Ctrl+Z, and relaunch."""

    sb: FleetSandbox
    ws_heal: dict[str, str]
    heal_sock: str
    heal_tmux_conf: str
    heal_sub_dir: str

    @classmethod
    def setUpClass(cls) -> None:
        require_tmux()
        require_nvim()
        cls.sb = FleetSandbox()
        cls.sb.setup_boot_sessions()
        cls.ws_heal = cls.sb.make_ws("heal-ws", ai_cmd="exec /bin/sh", ed_cmd="exec /bin/sh")
        cls.heal_sock = os.path.join(cls.sb.xdg_run, "nvim-ide-heal-ws.sock")
        heal_dot_dir = os.path.join(cls.ws_heal["dir"], "dotfiles")
        cls.heal_sub_dir = os.path.join(cls.ws_heal["dir"], "subdir")
        os.makedirs(heal_dot_dir, exist_ok=True)
        os.makedirs(cls.heal_sub_dir, exist_ok=True)
        cls.heal_tmux_conf = os.path.join(heal_dot_dir, ".tmux.conf")
        with open(cls.heal_tmux_conf, "w", encoding="utf-8") as htf:
            htf.write("".join(f"# line {ln}\n" for ln in range(1, 45)))

    @classmethod
    def tearDownClass(cls) -> None:
        if hasattr(cls, "sb"):
            cls.sb.cleanup()

    def _discover_pane_nvim_sockets(self, root_pid_str: str, sock_hint: str = "") -> list[str]:
        if not root_pid_str or not root_pid_str.isdigit():
            return []
        root_pid = int(root_pid_str)
        ps_out = subprocess.run(
            ["ps", "-eo", "pid=,ppid=,stat=,comm="],
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            text=True,
            check=False,
        ).stdout
        children: dict[int, list[int]] = {}
        comms: dict[int, str] = {}
        stats: dict[int, str] = {}
        for ln in ps_out.splitlines():
            parts = ln.split(None, 3)
            if len(parts) >= 4 and parts[0].isdigit() and parts[1].isdigit():
                p, pp = int(parts[0]), int(parts[1])
                children.setdefault(pp, []).append(p)
                stats[p] = parts[2].strip()
                comms[p] = parts[3].strip()
        queue = [root_pid]
        seen = {root_pid}
        found_pairs: list[tuple[int, int, str]] = []
        seen_socks: set[str] = set()
        search_dirs = [d for d in (os.path.dirname(sock_hint) if sock_hint else "", self.sb.xdg_run) if d and os.path.isdir(d)]
        while queue:
            cur = queue.pop(0)
            if "nvim" in comms.get(cur, ""):
                found_cur = False
                is_stopped = 1 if stats.get(cur, "").startswith("T") else 0
                for sd in search_dirs:
                    for match in sorted(glob.glob(os.path.join(sd, f"nvim.{cur}.*"))):
                        if match not in seen_socks:
                            seen_socks.add(match)
                            found_pairs.append((is_stopped, -cur, match))
                            found_cur = True
                if found_cur:
                    continue
            for ch in children.get(cur, ()):
                if ch not in seen:
                    seen.add(ch)
                    queue.append(ch)
        found_pairs.sort()
        return [m for _, _, m in found_pairs]

    def _safe_unlink(self, sock_p: str) -> None:
        try:
            os.unlink(sock_p)
        except FileNotFoundError:
            pass

    def _bind_dead_unix_sock(self, sock_p: str) -> None:
        for _ in range(20):
            self._safe_unlink(sock_p)
            s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            try:
                s.bind(sock_p)
                return
            except OSError:
                time.sleep(0.02)
            finally:
                s.close()
        self._safe_unlink(sock_p)
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        try:
            s.bind(sock_p)
        finally:
            s.close()

    def test_01_headless_non_editor_and_stale_socket_heal(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}

        # 1. Headless nvim in Editor pane + interactive nvim in Shell & AI panes must NEVER bind @ide_socket
        headless_ed = subprocess.Popen(
            ["nvim", "--clean", "--headless"],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            env={**self.sb.base_env, "NVIM_IDE_SOCKET": self.heal_sock},
        )
        try:
            self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], " nvim --clean --headless </dev/zero >/dev/null 2>&1 &", "C-m", check=True)
            self.sb.tmux("send-keys", "-t", self.ws_heal["tm"], " nvim --clean", "C-m", check=True)
            self.sb.tmux("send-keys", "-t", self.ws_heal["ai"], " nvim --clean", "C-m", check=True)
            tm_pid = self.sb.tmux_out("display-message", "-p", "-t", self.ws_heal["tm"], "#{pane_pid}")
            ai_pid_h = self.sb.tmux_out("display-message", "-p", "-t", self.ws_heal["ai"], "#{pane_pid}")
            ed_pid_h = self.sb.tmux_out("display-message", "-p", "-t", self.ws_heal["ed"], "#{pane_pid}")
            self.assertTrue(wait_until(lambda: bool(self._discover_pane_nvim_sockets(tm_pid, sock_hint=self.heal_sock)), timeout=5.0))
            self.assertTrue(wait_until(lambda: bool(self._discover_pane_nvim_sockets(ai_pid_h, sock_hint=self.heal_sock)), timeout=5.0))
            self.assertTrue(wait_until(lambda: bool(self._discover_pane_nvim_sockets(ed_pid_h, sock_hint=self.heal_sock)), timeout=5.0))
            r_no_steal = self.sb.run_cmd([ide_bin, "_internal", "heal-socket", "heal-ws"], env=down_env, check=False)
            self.assertNotEqual(r_no_steal.returncode, 0)
            self.assertFalse(os.path.exists(self.heal_sock))
        finally:
            headless_ed.terminate()
            headless_ed.wait(timeout=2)
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_heal["ed"], "-c", self.ws_heal["dir"], "exec /bin/sh", check=True)

        # 2. Interactive `nvim --clean` in Editor pane WITHOUT --listen + dead stale @ide_socket on disk
        self._bind_dead_unix_sock(self.heal_sock)
        ed_pid_clean = self.sb.tmux_out("display-message", "-p", "-t", self.ws_heal["ed"], "#{pane_pid}")
        self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], " env -u NVIM_IDE_PANE nvim --clean", "C-m", check=True)
        ed_ephem_socks = wait_until(
            lambda: (
                s
                if (s := self._discover_pane_nvim_sockets(ed_pid_clean, sock_hint=self.heal_sock))
                and self.sb.nvim_expr_eq(s[0], "string(len(nvim_list_uis()))", "1")
                else []
            ),
            timeout=6.0,
        )
        self.assertTrue(ed_ephem_socks)
        ed_ephem = ed_ephem_socks[0]

        self.sb.run_cmd([ide_bin, "_internal", "open-link", "", "dotfiles/.tmux.conf:37", self.ws_heal["dir"], "heal-ws"], env=down_env, check=True)
        self.assertTrue(
            wait_until(
                lambda: self.sb.nvim_expr_eq(
                    self.heal_sock,
                    "fnamemodify(bufname('%'), ':p') . ':' . line('.') . '|' . $IDE_SESSION",
                    f"{os.path.realpath(self.heal_tmux_conf)}:37|heal-ws",
                ),
                timeout=4.0,
            )
        )
        tm_ephem = self._discover_pane_nvim_sockets(tm_pid, sock_hint=self.heal_sock)[0]
        self.assertTrue(self.sb.nvim_expr_eq(tm_ephem, "bufname('%')", ""))

        # 3. Unsaved-buffer guard in quit, cd, and refresh all self-heal missing @ide_socket
        os.unlink(self.heal_sock)
        subprocess.run(
            ["nvim", "--headless", "--server", ed_ephem, "--remote-expr", "setline(1, 'unsaved-mod')"],
            env=self.sb.base_env,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=3,
            check=True,
        )
        r_quit_guard = self.sb.run_cmd([ide_bin, "quit", "heal-ws"], env=down_env, check=False)
        self.assertNotEqual(r_quit_guard.returncode, 0)
        self.assertTrue(os.path.exists(self.heal_sock))
        self.assertIn("Unsaved changes", self.sb.tmux_out("show-options", "-qv", "-t", "=heal-ws:", "@ide_quit_err"))

        os.unlink(self.heal_sock)
        self.sb.run_cmd([ide_bin, "_internal", "sessions-lines", "heal-ws"], env=down_env, check=True)
        self.assertIn("Unsaved changes", self.sb.tmux_out("show-options", "-qv", "-t", "=heal-ws:", "@ide_quit_err"))
        r_prev_unsaved = self.sb.run_cmd([ide_bin, "_internal", "session-preview", "heal-ws"], env=down_env, check=True)
        self.assertTrue(os.path.exists(self.heal_sock))
        self.assertIn("Unsaved changes", r_prev_unsaved.stdout)

        subprocess.run(
            ["nvim", "--headless", "--server", ed_ephem, "--remote-expr", "execute('edit!')"],
            env=self.sb.base_env,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=3,
            check=True,
        )
        os.unlink(self.heal_sock)
        self.sb.run_cmd([ide_bin, "_internal", "session-preview", "heal-ws"], env=down_env, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=heal-ws:", "@ide_quit_err"), "")

        os.unlink(self.heal_sock)
        self.sb.run_cmd([ide_bin, "cd", self.heal_sub_dir, "heal-ws"], env=down_env, check=True)
        self.assertTrue(self.sb.nvim_expr_eq(self.heal_sock, "getcwd()", os.path.realpath(self.heal_sub_dir)))

        os.unlink(self.heal_sock)
        r_ref_heal = self.sb.run_cmd([ide_bin, "refresh", "heal-ws"], env=down_env, check=True)
        self.assertTrue(os.path.exists(self.heal_sock))
        self.assertIn("(1 editor(s))", r_ref_heal.stdout)

    def test_02_solarized_ide_lua_guards_nested_ctrlz_and_relaunch(self) -> None:
        ide_bin = self.sb.ide_bin
        down_env = {**self.sb.base_env, "TMUX": ""}
        orig_home = os.path.expanduser("~")
        orig_xdg_data = os.environ.get("XDG_DATA_HOME") or os.path.join(orig_home, ".local", "share")
        orig_xdg_cache = os.environ.get("XDG_CACHE_HOME") or os.path.join(orig_home, ".cache")
        orig_xdg_state = os.environ.get("XDG_STATE_HOME") or os.path.join(orig_home, ".local", "state")

        init_lua_path = str(REPO_ROOT / "dotfiles" / ".config" / "nvim" / "init.lua")
        lock_json_path = str(REPO_ROOT / "dotfiles" / ".config" / "nvim" / "lazy-lock.json")
        with open(lock_json_path, "r", encoding="utf-8") as lf:
            lock_plugins = list(json.load(lf).keys())

        orig_lazy_root = os.path.join(orig_xdg_data, "nvim", "lazy")
        has_bootstrapped_lazy = (
            bool(lock_plugins)
            and os.path.isfile(os.path.join(orig_lazy_root, "lazy.nvim", "lua", "lazy", "init.lua"))
            and all(_has_valid_plugin_dir(os.path.join(orig_lazy_root, pname)) for pname in lock_plugins)
        )
        nvim_xdg_data = os.path.join(self.sb.root, "nvim_data")
        iso_nvim_dir = os.path.join(nvim_xdg_data, "nvim")
        os.makedirs(iso_nvim_dir, mode=0o700, exist_ok=True)
        if has_bootstrapped_lazy:
            for sub in ("lazy", "site"):
                src_sub = os.path.join(orig_xdg_data, "nvim", sub)
                if os.path.exists(src_sub):
                    os.symlink(src_sub, os.path.join(iso_nvim_dir, sub))
        else:
            os.makedirs(os.path.join(iso_nvim_dir, "lazy", "lazy.nvim"), exist_ok=True)

        os.makedirs(os.path.join(iso_nvim_dir, "mason", "bin"), exist_ok=True)
        reg_dir = os.path.join(iso_nvim_dir, "mason", "registries", "github", "mason-org", "mason-registry")
        os.makedirs(reg_dir, exist_ok=True)
        now_ts = int(time.time())
        mason_pairs = (
            ("clangd", "clangd"),
            ("rust-analyzer", "rust_analyzer"),
            ("gopls", "gopls"),
            ("lua-language-server", "lua_ls"),
            ("terraform-ls", "terraformls"),
            ("jdtls", "jdtls"),
        )
        with open(os.path.join(reg_dir, "registry.json"), "w", encoding="utf-8") as rjf:
            json.dump(
                [
                    {
                        "name": pkg,
                        "description": pkg,
                        "homepage": "https://example.invalid",
                        "licenses": ["MIT"],
                        "languages": [],
                        "categories": ["LSP"],
                        "source": {"id": f"pkg:generic/{pkg}@1.0.0"},
                        "neovim": {"lspconfig": lsp},
                    }
                    for pkg, lsp in mason_pairs
                ],
                rjf,
            )
        with open(os.path.join(reg_dir, "info.json"), "w", encoding="utf-8") as ijf:
            json.dump({"checksums": {}, "download_timestamp": now_ts, "version": "hermetic"}, ijf)
        for pkg, _ in mason_pairs:
            os.makedirs(os.path.join(iso_nvim_dir, "mason", "packages", pkg), exist_ok=True)
        reg_hash = hashlib.sha256(b"mason-org/mason-registry").hexdigest()

        mise_data_dir = os.environ.get("MISE_DATA_DIR") or os.path.join(orig_xdg_data, "mise")
        mise_cache_dir = os.environ.get("MISE_CACHE_DIR") or os.path.join(orig_xdg_cache, "mise")
        mise_state_dir = os.environ.get("MISE_STATE_DIR") or os.path.join(orig_xdg_state, "mise")

        def prep_nvim_instance_dirs(tag: str) -> tuple[str, str]:
            st_dir = os.path.join(self.sb.root, f"nvim_state_{tag}")
            ca_dir = os.path.join(self.sb.root, f"nvim_cache_{tag}")
            os.makedirs(st_dir, mode=0o700, exist_ok=True)
            os.makedirs(os.path.join(ca_dir, "nvim"), mode=0o700, exist_ok=True)
            with open(os.path.join(ca_dir, "nvim", "mason-registry-update"), "w", encoding="utf-8") as rfh:
                rfh.write(f"{reg_hash}\n{now_ts}")
            return st_dir, ca_dir

        def nvim_hermetic_overrides(st_dir: str, ca_dir: str) -> dict[str, str]:
            return {
                "XDG_DATA_HOME": nvim_xdg_data,
                "XDG_STATE_HOME": st_dir,
                "XDG_CACHE_HOME": ca_dir,
                "MISE_DATA_DIR": mise_data_dir,
                "MISE_CACHE_DIR": mise_cache_dir,
                "MISE_STATE_DIR": mise_state_dir,
                "NVIM_LOG_FILE": "/dev/null",
                "NVIM_TS_SKIP_AUTO_INSTALL": "1",
                "GIT_TERMINAL_PROMPT": "0",
                "HTTPS_PROXY": "http://127.0.0.1:1",
                "https_proxy": "http://127.0.0.1:1",
                "HTTP_PROXY": "http://127.0.0.1:1",
                "http_proxy": "http://127.0.0.1:1",
            }

        def write_nvim_launcher(
            tag: str,
            extra_args: tuple[str, ...] = (),
            extra_env: dict[str, str] | None = None,
            unset_vars: tuple[str, ...] = (),
        ) -> str:
            st_dir, ca_dir = prep_nvim_instance_dirs(tag)
            script_p = os.path.join(self.sb.tmux_tmp, f"nvim_launch_{tag}.sh")
            lines = ["#!/bin/sh"]
            for uvar in unset_vars:
                lines.append(f"unset {uvar}")
            kv = nvim_hermetic_overrides(st_dir, ca_dir)
            if extra_env:
                kv.update(extra_env)
            for k, v in kv.items():
                lines.append(f"export {k}={shlex.quote(v)}")
            arg_str = " ".join(shlex.quote(a) for a in extra_args)
            lines.append(f'exec nvim -i NONE -u {shlex.quote(init_lua_path)} {arg_str} "$@"')
            with open(script_p, "w", encoding="utf-8") as sf:
                sf.write("\n".join(lines) + "\n")
            os.chmod(script_p, 0o755)
            return script_p

        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_heal["ed"], "-c", self.ws_heal["dir"], "exec /bin/sh", check=True)
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_heal["tm"], "-c", self.ws_heal["dir"], "exec /bin/sh", check=True)
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_heal["ai"], "-c", self.ws_heal["dir"], "exec /bin/sh", check=True)
        self._safe_unlink(self.heal_sock)

        adhoc_pane = self.sb.tmux_out("split-window", "-h", "-P", "-F", "#{pane_id}", "-t", self.ws_heal["tm"], "-c", self.ws_heal["dir"], "exec /bin/sh")
        tm_launcher = write_nvim_launcher("tm", extra_env={"NVIM_IDE_SOCKET": self.heal_sock})
        adhoc_launcher = write_nvim_launcher("adhoc", extra_env={"NVIM_IDE_SOCKET": self.heal_sock})
        self.sb.tmux("send-keys", "-t", self.ws_heal["tm"], f" {shlex.quote(tm_launcher)}", "C-m", check=True)
        self.sb.tmux("send-keys", "-t", adhoc_pane, f" {shlex.quote(adhoc_launcher)}", "C-m", check=True)
        tm_pid2 = self.sb.tmux_out("display-message", "-p", "-t", self.ws_heal["tm"], "#{pane_pid}")
        adhoc_pid = self.sb.tmux_out("display-message", "-p", "-t", adhoc_pane, "#{pane_pid}")
        tm_socks2 = wait_until(lambda: self._discover_pane_nvim_sockets(tm_pid2, sock_hint=self.heal_sock), timeout=8.0)
        adhoc_socks2 = wait_until(lambda: self._discover_pane_nvim_sockets(adhoc_pid, sock_hint=self.heal_sock), timeout=8.0)
        self.assertTrue(tm_socks2)
        self.assertTrue(adhoc_socks2)
        self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(tm_socks2[0], "luaeval(\"require('solarized.ide')._socket_probe_state\")", "skipped_non_editor"), timeout=8.0))
        self.assertTrue(wait_until(lambda: self.sb.nvim_expr_eq(adhoc_socks2[0], "luaeval(\"require('solarized.ide')._socket_probe_state\")", "skipped_non_editor"), timeout=8.0))
        self.assertFalse(os.path.exists(self.heal_sock))

        self._bind_dead_unix_sock(self.heal_sock)
        ed_launcher = write_nvim_launcher("ed", unset_vars=("NVIM_IDE_PANE",))
        self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], f" {shlex.quote(ed_launcher)}", "C-m", check=True)
        self.assertTrue(
            wait_until(
                lambda: self.sb.nvim_expr_eq(self.heal_sock, "$IDE_SESSION . '|' . luaeval(\"require('solarized.ide')._socket_probe_state\")", "heal-ws|bound"),
                timeout=8.0,
            )
        )
        ed_srv_pid = subprocess.check_output(
            ["nvim", "--headless", "--server", self.heal_sock, "--remote-expr", "string(getpid())"],
            env=self.sb.base_env,
            stdin=subprocess.DEVNULL,
            text=True,
            timeout=3,
        ).strip()

        sub_state_file = os.path.join(self.sb.root, "sub_probe_state.txt")
        sub_lua = (
            "lua local ide = require('solarized.ide'); local n = 0; "
            "local function poll() n = n + 1; local st = ide._socket_probe_state; "
            "if (st ~= 'idle' and st ~= 'running') or n > 200 then "
            f"local f = io.open({sub_state_file!r}, 'w'); if f then f:write(tostring(st)); f:close() end; "
            "vim.cmd('qall!') else vim.defer_fn(poll, 25) end end; vim.defer_fn(poll, 20)"
        )
        st_sub, ca_sub = prep_nvim_instance_dirs("sub")
        sub_env = {
            **self.sb.sess_env("heal-ws", self.ws_heal["ed"]),
            **nvim_hermetic_overrides(st_sub, ca_sub),
            "NVIM_IDE_SOCKET": self.heal_sock,
        }
        rc_sub, _ = self.sb.run_pty_cmd(["nvim", "-i", "NONE", "-u", init_lua_path, "-c", sub_lua], sub_env, timeout_s=10.0)
        self.assertEqual(rc_sub, 0)
        sub_probe_st = read_text(sub_state_file).strip() if os.path.isfile(sub_state_file) else ""
        self.assertEqual(sub_probe_st, "live_peer")
        self.assertTrue(self.sb.nvim_expr_eq(self.heal_sock, "string(getpid())", ed_srv_pid))

        # 5. Nested :!nvim and :terminal nvim inside nvim --clean
        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_heal["ed"], "-c", self.ws_heal["dir"], "exec /bin/sh", check=True)
        self._safe_unlink(self.heal_sock)
        ed_pid_bang = self.sb.tmux_out("display-message", "-p", "-t", self.ws_heal["ed"], "#{pane_pid}")
        self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], " env -u NVIM_IDE_PANE nvim --clean -c 'let g:is_outer_ed = 77'", "C-m", check=True)
        outer_bang_socks = wait_until(
            lambda: (
                s
                if (s := self._discover_pane_nvim_sockets(ed_pid_bang, sock_hint=self.heal_sock))
                and self.sb.nvim_expr_eq(s[0], "string(get(g:, 'is_outer_ed', 0))", "77")
                else []
            ),
            timeout=6.0,
        )
        self.assertTrue(outer_bang_socks)

        bang_marker = os.path.join(self.ws_heal["dir"], ".bang_inner_ready")
        bang_release = os.path.join(self.ws_heal["dir"], ".bang_inner_release")
        bang_done = os.path.join(self.ws_heal["dir"], ".bang_inner_done")
        bang_lua = (
            'lua vim.api.nvim_create_autocmd("VimLeavePre", { once = true, callback = function() '
            f'io.open({bang_done!r}, "w"):close() end }}); '
            'local ide = require("solarized.ide"); local uv = vim.uv or vim.loop; local n = 0; '
            f'local function wait_rel(m) if (uv and uv.fs_stat({bang_release!r})) or m > 160 then vim.cmd("qall!") '
            'else vim.defer_fn(function() wait_rel(m + 1) end, 25) end end; '
            'local function wait_probe() n = n + 1; local st = ide._socket_probe_state; '
            'if (st ~= "idle" and st ~= "running") or n > 200 then '
            f'local f = io.open({bang_marker!r}, "w"); if f then f:write(tostring(st)); f:close() end; '
            "wait_rel(0) else vim.defer_fn(wait_probe, 25) end end; vim.defer_fn(wait_probe, 20)"
        )
        outer_pid_cnt = len(_pane_tree_pids(ed_pid_bang))
        bang_launcher = write_nvim_launcher("bang", extra_args=("-c", bang_lua))
        self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], f":!{shlex.quote(bang_launcher)}", "C-m", check=True)
        self.assertTrue(wait_until(lambda: os.path.exists(bang_marker), timeout=8.0))
        try:
            bang_probe_st = read_text(bang_marker).strip()
            self.assertIn(bang_probe_st, ("skipped_headless", "skipped_ancestry:nested_nvim"))
            self.assertFalse(os.path.exists(self.heal_sock))
            self.assertEqual(self._discover_pane_nvim_sockets(ed_pid_bang, sock_hint=self.heal_sock), outer_bang_socks)
        finally:
            open(bang_release, "w", encoding="utf-8").close()
        self.assertTrue(wait_until(lambda: os.path.exists(bang_done) and len(_pane_tree_pids(ed_pid_bang)) <= outer_pid_cnt, timeout=6.0))
        self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], "C-m", check=True)

        term_marker = os.path.join(self.ws_heal["dir"], ".term_inner_ready")
        term_release = os.path.join(self.ws_heal["dir"], ".term_inner_release")
        term_done = os.path.join(self.ws_heal["dir"], ".term_inner_done")
        term_lua = (
            'lua vim.api.nvim_create_autocmd("VimLeavePre", { once = true, callback = function() '
            f'io.open({term_done!r}, "w"):close() end }}); '
            'local ide = require("solarized.ide"); local uv = vim.uv or vim.loop; local n = 0; '
            f'local function wait_rel(m) if (uv and uv.fs_stat({term_release!r})) or m > 160 then vim.cmd("qall!") '
            'else vim.defer_fn(function() wait_rel(m + 1) end, 25) end end; '
            'local function wait_probe() n = n + 1; local st = ide._socket_probe_state; '
            'if (st ~= "idle" and st ~= "running") or n > 200 then '
            f'local f = io.open({term_marker!r}, "w"); if f then f:write(tostring(st)); f:close() end; '
            "wait_rel(0) else vim.defer_fn(wait_probe, 25) end end; vim.defer_fn(wait_probe, 20)"
        )
        term_launcher = write_nvim_launcher("term_nested", extra_args=("-c", term_lua), unset_vars=("NVIM", "NVIM_LISTEN_ADDRESS"))
        self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], f":terminal {shlex.quote(term_launcher)}", "C-m", check=True)
        self.assertTrue(wait_until(lambda: os.path.exists(term_marker), timeout=8.0))
        try:
            term_probe_st = read_text(term_marker).strip()
            self.assertEqual(term_probe_st, "skipped_ancestry:nested_nvim")
            self.assertFalse(os.path.exists(self.heal_sock))
            self.assertEqual(self._discover_pane_nvim_sockets(ed_pid_bang, sock_hint=self.heal_sock), outer_bang_socks)
        finally:
            open(term_release, "w", encoding="utf-8").close()
        self.assertTrue(wait_until(lambda: os.path.exists(term_done), timeout=6.0))
        subprocess.run(
            ["nvim", "--headless", "--server", outer_bang_socks[0], "--remote-expr", "execute('bd!')"],
            env=self.sb.base_env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=3,
            check=False,
        )
        self.assertTrue(wait_until(lambda: self.sb.run_cmd([ide_bin, "_internal", "heal-socket", "heal-ws"], env=down_env, check=False).returncode == 0, timeout=4.0))
        self.assertTrue(self.sb.nvim_expr_eq(self.heal_sock, "string(g:is_outer_ed)", "77"))

        # 6. Special chars (spaces + single quotes) in @ide_socket + Ctrl+Z + relaunch
        weird_sock_dir = os.path.join(self.sb.xdg_run, "sp 'dir")
        weird_sock = os.path.join(weird_sock_dir, "nvim-ide-heal-ws.sock")
        self.sb.tmux("set-option", "-t", "=heal-ws:", "@ide_socket", weird_sock, check=True)
        self.sb.run_cmd([ide_bin, "_internal", "heal-socket", "heal-ws"], env=down_env, check=True)
        self.assertTrue(self.sb.nvim_expr_eq(weird_sock, "string(g:is_outer_ed)", "77"))
        self.sb.tmux("set-option", "-t", "=heal-ws:", "@ide_socket", self.heal_sock, check=True)

        if shutil.which("bash"):
            self.sb.tmux("respawn-pane", "-k", "-t", self.ws_heal["ed"], "-c", self.ws_heal["dir"], "exec bash --norc --noprofile -i", check=True)
            self._safe_unlink(self.heal_sock)
            ed_pid_cz = self.sb.tmux_out("display-message", "-p", "-t", self.ws_heal["ed"], "#{pane_pid}")
            self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], " nvim --clean -c 'let g:cz_ord = 1'", "C-m", check=True)
            self.assertTrue(
                wait_until(
                    lambda: len(s := self._discover_pane_nvim_sockets(ed_pid_cz, sock_hint=self.heal_sock)) == 1
                    and self.sb.nvim_expr_eq(s[0], "string(get(g:, 'cz_ord', 0))", "1"),
                    timeout=5.0,
                )
            )
            self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], "C-z", check=True)
            self.assertTrue(wait_until(lambda: self.sb.tmux_out("display-message", "-p", "-t", self.ws_heal["ed"], "#{pane_current_command}") == "bash", timeout=4.0))
            self.sb.tmux("send-keys", "-t", self.ws_heal["ed"], " nvim --clean -c 'let g:cz_ord = 2'", "C-m", check=True)
            self.assertTrue(
                wait_until(
                    lambda: len(s := self._discover_pane_nvim_sockets(ed_pid_cz, sock_hint=self.heal_sock)) == 2
                    and self.sb.nvim_expr_eq(s[0], "string(get(g:, 'cz_ord', 0))", "2"),
                    timeout=5.0,
                )
            )
            t0_cz = time.monotonic()
            self.sb.run_cmd([ide_bin, "_internal", "heal-socket", "heal-ws"], env=down_env, check=True)
            dt_cz = time.monotonic() - t0_cz
            self.assertLess(dt_cz, 3.0)
            self.assertTrue(self.sb.nvim_expr_eq(self.heal_sock, "string(g:cz_ord)", "2"))

        self.sb.tmux("respawn-pane", "-k", "-t", self.ws_heal["ed"], "-c", self.ws_heal["dir"], "exec /bin/sh", check=True)
        self.sb.tmux("set-option", "-t", "=heal-ws:", "@ide_quit_err", "Stale quit warning", check=True)
        self._bind_dead_unix_sock(self.heal_sock)
        self.sb.run_cmd([ide_bin, "_internal", "sessions-lines", "heal-ws"], env=down_env, check=True)
        self.assertEqual(self.sb.tmux_out("show-options", "-qv", "-t", "=heal-ws:", "@ide_quit_err"), "")
        self.sb.run_cmd([ide_bin, "open", "--preview", f"{self.heal_tmux_conf}:37", "heal-ws"], env=down_env, check=True)
        self.assertTrue(
            wait_until(
                lambda: self.sb.nvim_expr_eq(self.heal_sock, "fnamemodify(bufname('%'), ':p') . ':' . line('.')", f"{os.path.realpath(self.heal_tmux_conf)}:37"),
                timeout=5.0,
            )
        )

        cur_ed_p = self.sb.tmux_out("show-options", "-qv", "-t", "=heal-ws:", "@ide_editor_pane")
        self.sb.tmux("kill-pane", "-t", cur_ed_p, check=True)
        self._bind_dead_unix_sock(self.heal_sock)
        self.sb.run_cmd([ide_bin, "_internal", "open-link", "", "dotfiles/.tmux.conf:41", self.ws_heal["dir"], "heal-ws"], env=down_env, check=True)
        self.assertTrue(
            wait_until(
                lambda: self.sb.nvim_expr_eq(self.heal_sock, "fnamemodify(bufname('%'), ':p') . ':' . line('.')", f"{os.path.realpath(self.heal_tmux_conf)}:41"),
                timeout=5.0,
            )
        )

        for rem_s in (*tm_socks2, *adhoc_socks2):
            if os.path.exists(rem_s):
                subprocess.run(
                    ["nvim", "--headless", "--server", rem_s, "--remote-send", "<C-\\><C-n><Cmd>qall!<CR>"],
                    env=self.sb.base_env,
                    stdin=subprocess.DEVNULL,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                    timeout=2,
                    check=False,
                )
        self.sb.run_cmd([ide_bin, "quit", "--force", "heal-ws"], env=down_env, check=True)

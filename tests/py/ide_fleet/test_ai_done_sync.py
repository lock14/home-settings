"""Integration tests for AI turn completion Neovim reload, PR cache invalidation, and image refresh RPC."""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import tempfile
import time
import unittest

from ide_fleet.harness import (
    IDE_SRC,
    REPO_ROOT,
    require_nvim,
    require_tmux,
)


class TestAiDoneSync(unittest.TestCase):
    """Verify ide state done buffer reload, PR cache staleness, and _internal refresh-images."""

    def test_ai_done_sync_and_refresh_images(self) -> None:
        require_tmux()
        nvim_bin = require_nvim()
        nvim_lua_dir = str(REPO_ROOT / "dotfiles" / ".config" / "nvim" / "lua")

        short_tmp = "/tmp" if os.path.isdir("/tmp") else None
        tmp = tempfile.mkdtemp(prefix="ide-ai-done-sync-", dir=short_tmp)
        tmux_tmp = os.path.join(tmp, "tmux-tmp")
        xdg_run = os.path.join(tmp, "xdg-run")
        pr_cache = os.path.join(tmp, "pr-cache")
        ws_dir = os.path.join(tmp, "repo")
        os.makedirs(tmux_tmp, mode=0o700, exist_ok=True)
        os.makedirs(xdg_run, mode=0o700, exist_ok=True)
        os.makedirs(pr_cache, mode=0o700, exist_ok=True)
        os.makedirs(ws_dir, exist_ok=True)

        base_env = {
            k: v
            for k, v in os.environ.items()
            if k not in ("TMUX", "TMUX_PANE", "NVIM_IDE_SOCKET", "NVIM_IDE_PANE", "IDE_SESSION", "IDE_SKIP_CHECKTIME")
        }
        base_env.update(
            {
                "TMUX_TMPDIR": tmux_tmp,
                "XDG_RUNTIME_DIR": xdg_run,
                "GIT_PR_CACHE_DIR": pr_cache,
                "NVIM_LOG_FILE": "/dev/null",
                "IDE_NOTIFY": "0",
            }
        )

        sock = os.path.join(xdg_run, "nvim-ide-sync-ws.sock")
        nvim_proc: subprocess.Popen[bytes] | None = None
        try:
            subprocess.run(["git", "init", "-q", "-b", "feat/ai-sync", ws_dir], env=base_env, check=True)
            subprocess.run(
                ["git", "-C", ws_dir, "remote", "add", "origin", "https://github.com/example/repo.git"],
                env=base_env,
                check=True,
            )
            wt_root = ws_dir
            gitdir = os.path.join(ws_dir, ".git")
            commondir = gitdir
            self.assertTrue(os.path.isdir(commondir))
            repo_key = re.sub(r"[^A-Za-z0-9._-]", "_", os.path.realpath(commondir))
            state_file = os.path.join(pr_cache, f"{repo_key}.state")
            lock_file = f"{state_file}.lock"
            with open(state_file, "w", encoding="utf-8") as fh:
                fh.write("feat/ai-sync|42|https://github.com/example/repo/pull/42|9999999999\n")
            with open(lock_file, "w", encoding="utf-8") as fh:
                fh.write("9999999999\n")

            note_file = os.path.join(ws_dir, "note.txt")
            with open(note_file, "w", encoding="utf-8") as fh:
                fh.write("before-ai-edit\n")

            lua_init = (
                f"lua package.path = {nvim_lua_dir!r} .. '/?.lua;' .. package.path; "
                "vim.o.autoread = true; "
                "require('solarized.autocmds').setup({}); "
                "_G._img_hits = 0; "
                "_G.refresh_home_settings_images = function() _G._img_hits = _G._img_hits + 1; return _G._img_hits end"
            )
            nvim_proc = subprocess.Popen(
                [nvim_bin, "--headless", "-u", "NONE", "-i", "NONE", "--listen", sock, "-c", lua_init, note_file],
                cwd=ws_dir,
                env=base_env,
                stdin=subprocess.DEVNULL,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            for _ in range(60):
                if os.path.exists(sock):
                    res = subprocess.run(
                        [nvim_bin, "--headless", "--server", sock, "--remote-expr", "getline(1)"],
                        env=base_env,
                        stdout=subprocess.PIPE,
                        stderr=subprocess.DEVNULL,
                        text=True,
                        timeout=3,
                        check=False,
                    )
                    if res.returncode == 0 and res.stdout.strip() == "before-ai-edit":
                        break
                time.sleep(0.05)

            def nvim_eval(expr: str) -> str:
                res = subprocess.run(
                    [nvim_bin, "--headless", "--server", sock, "--remote-expr", expr],
                    env=base_env,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.DEVNULL,
                    text=True,
                    timeout=3,
                    check=True,
                )
                return res.stdout.strip()

            self.assertEqual(nvim_eval("getline(1)"), "before-ai-edit")

            subprocess.run(
                ["tmux", "new-session", "-d", "-s", "sync-ws", "-n", "ide", "-c", ws_dir, "exec sleep 60"],
                env=base_env,
                check=True,
            )
            subprocess.run(
                [
                    "tmux",
                    "set-option", "-q", "-t", "=sync-ws:", "@ide_session", "sync-ws",
                    ";", "set-option", "-q", "-t", "=sync-ws:", "@ide_socket", sock,
                    ";", "set-option", "-q", "-t", "=sync-ws:", "@ide_workdir", ws_dir,
                    ";", "set-option", "-q", "-t", "=sync-ws:", "@ide_initial_root", ws_dir,
                    ";", "set-option", "-q", "-t", "=sync-ws:", "@ide_ai_cli", "agy",
                ],
                env=base_env,
                check=True,
            )

            # 1. IDE_SKIP_CHECKTIME=1 skips Editor reload on done
            with open(note_file, "w", encoding="utf-8") as fh:
                fh.write("after-ai-edit-1\n")
            st_now = os.stat(note_file)
            os.utime(note_file, (st_now.st_atime + 2, st_now.st_mtime + 2))
            subprocess.run(
                [IDE_SRC, "state", "done", "sync-ws"],
                env={**base_env, "IDE_SKIP_CHECKTIME": "1"},
                check=True,
            )
            self.assertEqual(nvim_eval("getline(1)"), "before-ai-edit")

            # 2. Normal ide state done reloads unmodified buffer AND marks PR cache stale while preserving URL
            subprocess.run([IDE_SRC, "state", "running", "sync-ws"], env=base_env, check=True)
            with open(lock_file, "w", encoding="utf-8") as fh:
                fh.write("9999999999\n")
            with open(state_file, "w", encoding="utf-8") as fh:
                fh.write("feat/ai-sync|42|https://github.com/example/repo/pull/42|9999999999\n")
            subprocess.run([IDE_SRC, "state", "done", "sync-ws"], env=base_env, check=True)
            self.assertEqual(nvim_eval("getline(1)"), "after-ai-edit-1")
            self.assertFalse(os.path.exists(lock_file))
            with open(state_file, "r", encoding="utf-8") as fh:
                state_txt = fh.read().strip()
            self.assertEqual(state_txt, "feat/ai-sync|42|https://github.com/example/repo/pull/42|0")
            pr_out = subprocess.check_output(
                [IDE_SRC, "vcs", "pr-badge", "feat/ai-sync", "", gitdir, commondir, wt_root],
                env={**base_env, "GIT_PR_CACHE_DIR": pr_cache},
                text=True,
            ).strip()
            pr_num, pr_url = (pr_out.split("|", 1) + [""])[:2]
            self.assertEqual((pr_num, pr_url), ("42", "https://github.com/example/repo/pull/42"))

            # 3. Unsaved local edits in Neovim are never clobbered by ide state done
            nvim_eval("setline(1, 'local-unsaved-edit')")
            with open(note_file, "w", encoding="utf-8") as fh:
                fh.write("after-ai-edit-2\n")
            st2 = os.stat(note_file)
            os.utime(note_file, (st2.st_atime + 4, st2.st_mtime + 4))
            subprocess.run([IDE_SRC, "state", "done", "sync-ws"], env=base_env, check=True)
            self.assertEqual(nvim_eval("getline(1)"), "local-unsaved-edit")

            # 4. ide _internal refresh-images triggers _G.refresh_home_settings_images over fast AF_UNIX RPC
            subprocess.run([IDE_SRC, "_internal", "refresh-images", "sync-ws"], env=base_env, check=True)
            self.assertEqual(nvim_eval("luaeval('_G._img_hits')"), "1")
        finally:
            if nvim_proc is not None:
                try:
                    subprocess.run(
                        [nvim_bin, "--headless", "--server", sock, "--remote-send", "<C-\\><C-n><Cmd>qall!<CR>"],
                        env=base_env,
                        stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                        timeout=2,
                        check=False,
                    )
                    nvim_proc.wait(timeout=2)
                except Exception:
                    nvim_proc.kill()
            sock_cleanup = os.path.join(tmux_tmp, f"tmux-{os.getuid()}", "default")
            subprocess.run(
                ["tmux", "-S", sock_cleanup, "kill-server"],
                env={**base_env, "TMUX": "", "TMUX_PANE": ""},
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                check=False,
            )
            shutil.rmtree(tmp, ignore_errors=True)

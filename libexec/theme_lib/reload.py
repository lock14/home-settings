"""Theme state materialization, backup-safe symlinking, and live RPC reload
dispatch.
"""

from __future__ import annotations

import getpass
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile
import time

from theme_lib.generators import (
    build_fzf_color_opts,
    generate_active_theme_file_text,
    generate_btop_config_text,
    generate_btop_theme_text,
    generate_ghostty_config_text,
    generate_ghostty_theme_text,
    generate_git_config_text,
    generate_jj_config_text,
    generate_p10k_theme_text,
    generate_tealdeer_config_text,
    generate_theme_env_sh,
    generate_tmtheme_text,
    generate_tmux_theme_text,
    generate_zsh_theme_text,
)
from theme_lib.palette import (
    ThemePalette,
    ansi_palette_hex_list,
    get_xdg_cache_home,
    get_xdg_config_home,
)
from theme_lib.sync import sync_managed_repo_assets


def atomic_write_bytes(dst_path: Path, data: bytes, mode: int = 0o644) -> None:
    """Atomically write bytes to dst_path via a sibling temporary file."""
    dst_path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=f".{dst_path.name}.tmp.", dir=str(dst_path.parent))
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "wb") as fh:
            fh.write(data)
        os.chmod(tmp_path, mode)
        os.replace(tmp_path, dst_path)
    except BaseException:
        try:
            tmp_path.unlink(missing_ok=True)
        except OSError:
            pass
        raise


def atomic_write_text(
    dst_path: Path,
    text: str,
    encoding: str = "utf-8",
    mode: int = 0o644,
) -> None:
    """Atomically write text to dst_path via a sibling temporary file."""
    atomic_write_bytes(dst_path, text.encode(encoding), mode=mode)


def sync_symlink(src_path: Path, dst_path: Path) -> None:
    """Atomically link dst_path to src_path, backing up any physical target
    first.
    """
    dst_path.parent.mkdir(parents=True, exist_ok=True)
    if not dst_path.is_symlink() and dst_path.exists():
        ts = int(time.time())
        bak = dst_path.parent / f"{dst_path.name}.bak.{ts}"
        idx = 1
        while bak.exists() or bak.is_symlink():
            bak = dst_path.parent / f"{dst_path.name}.bak.{ts}.{idx}"
            idx += 1
        dst_path.rename(bak)
    for attempt in range(32):
        tmp_link = dst_path.parent / f".{dst_path.name}.tmp.{os.getpid()}.{attempt}"
        try:
            tmp_link.symlink_to(src_path)
            try:
                os.replace(tmp_link, dst_path)
                return
            except BaseException:
                tmp_link.unlink(missing_ok=True)
                raise
        except FileExistsError:
            continue
    raise FileExistsError(f"Could not allocate temporary symlink near {dst_path}")


def emit_live_osc_sequences(theme: ThemePalette) -> None:
    """Emit live OSC 10, 11, 12, and OSC 4 palette escape sequences to active
    TTY.
    """
    if not (sys.stdout.isatty() or os.environ.get("THEME_FORCE_OSC") == "1"):
        return
    if os.environ.get("NO_COLOR"):
        return
    term_lc = (os.environ.get("TERM") or "").strip().lower()
    if term_lc in ("dumb", "linux"):
        return
    in_tmux = bool(os.environ.get("TMUX"))
    tmux_pane = os.environ.get("TMUX_PANE", "").strip()
    tmux_bin = shutil.which("tmux") if in_tmux and tmux_pane else None
    saved_passthrough: str | None = None
    toggled_passthrough = False
    if tmux_bin:
        try:
            probe = subprocess.run(
                [tmux_bin, "show-options", "-p", "-v", "-t", tmux_pane, "allow-passthrough"],
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                text=True,
                timeout=2,
                check=False,
            )
            cur_val = probe.stdout.strip() if probe.returncode == 0 else ""
            if cur_val:
                saved_passthrough = cur_val
            if cur_val not in ("on", "all"):
                subprocess.run(
                    [tmux_bin, "set-option", "-p", "-q", "-t", tmux_pane, "allow-passthrough", "on"],
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                    timeout=2,
                    check=False,
                )
                toggled_passthrough = True
        except (OSError, subprocess.SubprocessError):
            pass

    seqs = [
        f"\033]10;{theme['BASE0']}\007",
        f"\033]11;{theme['BASE03']}\007",
        f"\033]12;{theme['BASE0']}\007",
    ]
    for idx, col in enumerate(ansi_palette_hex_list(theme)):
        seqs.append(f"\033]4;{idx};{col}\007")

    out = []
    for s in seqs:
        if in_tmux:
            escaped = s.replace("\033", "\033\033")
            out.append(f"\033Ptmux;{escaped}\033\\")
        else:
            out.append(s)
    try:
        sys.stdout.write("".join(out))
        sys.stdout.flush()
    except OSError:
        pass
    finally:
        if toggled_passthrough and tmux_bin:
            try:
                if saved_passthrough is not None:
                    restore_cmd = [
                        tmux_bin, "set-option", "-p", "-q", "-t", tmux_pane,
                        "allow-passthrough", saved_passthrough,
                    ]
                else:
                    restore_cmd = [
                        tmux_bin, "set-option", "-p", "-qu", "-t", tmux_pane,
                        "allow-passthrough",
                    ]
                subprocess.run(
                    restore_cmd,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                    timeout=2,
                    check=False,
                )
            except (OSError, subprocess.SubprocessError):
                pass


def discover_nvim_sockets() -> list[Path]:
    """Discover live Neovim RPC sockets while strictly honoring
    THEME_NVIM_SOCKET_DIR isolation.
    """
    sockets: list[Path] = []
    sock_dir_override = os.environ.get("THEME_NVIM_SOCKET_DIR", "").strip()
    if sock_dir_override:
        sock_dir_path = Path(sock_dir_override)
        if sock_dir_path.is_dir():
            for pat in ("*.sock", "nvim.*.0", "*/nvim.*.0"):
                for p in sock_dir_path.glob(pat):
                    if p not in sockets:
                        sockets.append(p)
        return sockets

    tmp_override = os.environ.get("THEME_TMP_DIR", "").strip()
    default_tmp = Path(tmp_override) if tmp_override else Path("/tmp")

    env_sock = os.environ.get("NVIM_IDE_SOCKET", "").strip()
    if env_sock:
        sockets.append(Path(env_sock))
    if default_tmp.is_dir():
        for p in default_tmp.glob("nvim-ide-*.sock"):
            if p not in sockets:
                sockets.append(p)
    xdg_rt = os.environ.get("XDG_RUNTIME_DIR", "").strip()
    if xdg_rt and Path(xdg_rt).is_dir():
        for pat in ("nvim-ide-*.sock", "nvim.*.0", "*/nvim.*.0"):
            for p in Path(xdg_rt).glob(pat):
                if p not in sockets:
                    sockets.append(p)
    try:
        nvim_user = os.environ.get("USER", "").strip() or getpass.getuser()
    except Exception:
        nvim_user = ""
    if nvim_user:
        tmp_candidates = [default_tmp]
        if not tmp_override:
            env_tmp = os.environ.get("TMPDIR", "").strip()
            if env_tmp:
                env_tmp_path = Path(env_tmp)
                if env_tmp_path not in tmp_candidates:
                    tmp_candidates.insert(0, env_tmp_path)
        for base_tmp in tmp_candidates:
            user_nvim_dir = base_tmp / f"nvim.{nvim_user}"
            if user_nvim_dir.is_dir():
                for pat in ("nvim.*.0", "*/nvim.*.0"):
                    for p in user_nvim_dir.glob(pat):
                        if p not in sockets:
                            sockets.append(p)
    return sockets


def _try_nvim_socket_theme_reload(sock: Path, timeout: float = 1.5) -> bool:
    """Evaluate `v:lua.apply_home_settings_theme()` directly over `AF_UNIX`
    MsgPack-RPC.
    """
    import socket
    import struct

    expr_b = b"v:lua.apply_home_settings_theme()"
    req = (
        b"\x94\x00\x01\xa9nvim_eval\x91"
        + struct.pack(">BB", 0xD9, len(expr_b))
        + expr_b
    )
    try:
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as client:
            client.settimeout(timeout)
            client.connect(str(sock))
            client.sendall(req)
            resp = bytearray()
            while len(resp) < 5:
                chunk = client.recv(4096)
                if not chunk:
                    break
                resp.extend(chunk)
            return (
                len(resp) >= 5
                and resp[0] == 0x94
                and resp[1] == 0x01
                and resp[2] == 0x01
                and resp[3] == 0xC0
            )
    except OSError:
        return False


def broadcast_live_reloads(theme: ThemePalette, state_dir: Path, repo_dir: Path) -> None:
    """Broadcast active palette updates to TTY OSC, Tmux, Neovim RPC, and OS
    terminals.
    """
    emit_live_osc_sequences(theme)

    # 1. Live Tmux reload inside tmux or under THEME_LIVE_TMUX / TMUX_TMPDIR
    tmux_conf = state_dir / "tmux-theme.conf"
    if shutil.which("tmux") and tmux_conf.is_file():
        if os.environ.get("TMUX") or os.environ.get("TMUX_TMPDIR") or os.environ.get("THEME_LIVE_TMUX") == "1":
            home_tmux_conf = Path(os.environ.get("HOME", str(Path.home()))) / ".tmux.conf"
            if home_tmux_conf.is_file():
                probe = subprocess.run(
                    ["tmux", "display-message", "-p", "#{@ide_tmux_conf_loaded}\t#{status-left}"],
                    stdout=subprocess.PIPE,
                    stderr=subprocess.DEVNULL,
                    text=True,
                    timeout=5,
                    check=False,
                )
                if probe.returncode == 0:
                    loaded_flag, _, cur_sleft = probe.stdout.strip("\r\n").partition("\t")
                    if loaded_flag == "1" and "@hs_c_" not in cur_sleft:
                        subprocess.run(
                            ["tmux", "source-file", str(home_tmux_conf)],
                            stdout=subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL,
                            timeout=5,
                            check=False,
                        )
            fzf_str = build_fzf_color_opts(theme, include_layout=True)
            tmux_batch: list[str] = ["tmux", "source-file", str(tmux_conf)]
            for k, v in (
                ("HOME_SETTINGS_THEME", theme["THEME_ID"]),
                ("HOME_SETTINGS_THEME_MODE", theme["THEME_MODE"]),
                ("BAT_THEME", theme["BAT_THEME_NAME"]),
                ("FZF_DEFAULT_OPTS", fzf_str),
            ):
                tmux_batch.extend([";", "set-environment", "-g", k, v])
            try:
                subprocess.run(
                    tmux_batch,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                    timeout=5,
                    check=False,
                )
            except (OSError, subprocess.SubprocessError):
                pass

    # 2. Live Neovim RPC reload across active IDE and standalone server sockets
    if os.environ.get("THEME_LIVE_NVIM", "1") != "0":
        has_nvim_bin = bool(shutil.which("nvim"))
        skip_sock = os.environ.get("THEME_SKIP_NVIM_SOCKET", "").strip()
        skip_resolved = Path(skip_sock).resolve() if skip_sock else None
        uid = os.getuid()
        for sock in discover_nvim_sockets():
            try:
                if skip_resolved and sock.resolve() == skip_resolved:
                    continue
                st = sock.stat()
                if stat.S_ISSOCK(st.st_mode) and st.st_uid == uid:
                    if _try_nvim_socket_theme_reload(sock):
                        continue
                    if not has_nvim_bin:
                        continue
                    nvim_rpc_env = os.environ.copy()
                    nvim_rpc_env.setdefault("NVIM_LOG_FILE", "/dev/null")
                    subprocess.run(
                        [
                            "nvim",
                            "--headless",
                            "--server",
                            str(sock),
                            "--remote-expr",
                            "v:lua.apply_home_settings_theme()",
                        ],
                        env=nvim_rpc_env,
                        stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                        timeout=3,
                        check=False,
                    )
            except (OSError, subprocess.SubprocessError):
                pass

    # 3. Terminal profile updates (Ghostty, GNOME Terminal, macOS Terminal.app)
    if os.environ.get("THEME_UPDATE_TERMINAL_PROFILE", "1") != "0":
        if shutil.which("pkill"):
            uid_str = str(os.getuid())
            for proc_name in ("ghostty", "Ghostty"):
                try:
                    subprocess.run(
                        ["pkill", "-USR2", "-u", uid_str, "-x", proc_name],
                        stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                        timeout=5,
                        check=False,
                    )
                except (OSError, subprocess.SubprocessError):
                    pass
        is_macos = sys.platform == "darwin" or os.environ.get("OS") == "macos"
        in_ssh = bool(
            os.environ.get("SSH_CONNECTION")
            or os.environ.get("SSH_TTY")
            or os.environ.get("SSH_CLIENT")
        )
        if is_macos:
            mt_script = repo_dir / "bin" / "macos-terminal-solarized"
            if mt_script.is_file():
                try:
                    subprocess.run(
                        [str(mt_script), f"--theme={theme['THEME_ID']}"],
                        stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                        timeout=10,
                        check=False,
                    )
                except (OSError, subprocess.SubprocessError):
                    pass
        elif not in_ssh:
            gt_script = repo_dir / "bin" / "gnome-terminal-solarized"
            if gt_script.is_file() and shutil.which("dconf") and shutil.which("gsettings"):
                try:
                    subprocess.run(
                        [str(gt_script), f"--theme={theme['THEME_ID']}"],
                        stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                        timeout=10,
                        check=False,
                    )
                except (OSError, subprocess.SubprocessError):
                    pass


def _materialize_themed_app_dir(
    *,
    theme: ThemePalette,
    repo_app_dir: Path,
    active_app_dir: Path,
    xdg_app_dir: Path,
    config_filename: str,
    config_content: str,
    theme_filename: str | None = None,
    theme_content: str | None = None,
    extra_symlink_files: tuple[str, ...] = (),
) -> None:
    """Materialize an active XDG app config directory without dirtying tracked
    repo dotfiles.
    """
    active_app_dir.mkdir(parents=True, exist_ok=True)
    if theme_filename is not None and theme_content is not None:
        active_themes = active_app_dir / "themes"
        active_themes.mkdir(parents=True, exist_ok=True)
        repo_themes = repo_app_dir / "themes"
        if repo_themes.is_dir():
            for item in repo_themes.iterdir():
                if item.is_file():
                    sync_symlink(item, active_themes / item.name)
        custom_theme_path = active_themes / theme_filename
        if theme.get("SOURCE", "builtin") == "user" or not (repo_themes / theme_filename).is_file():
            atomic_write_text(custom_theme_path, theme_content)

    for extra_name in extra_symlink_files:
        src_extra = repo_app_dir / extra_name
        if src_extra.is_file():
            sync_symlink(src_extra, active_app_dir / extra_name)

    atomic_write_text(active_app_dir / config_filename, config_content)
    if theme["THEME_ID"] == "solarized-dark" and theme.get("SOURCE", "builtin") != "user" and repo_app_dir.is_dir():
        sync_symlink(repo_app_dir, xdg_app_dir)
    else:
        sync_symlink(active_app_dir, xdg_app_dir)


def _sync_bat_themes(theme: ThemePalette, repo_dir: Path, bat_themes_dir: Path) -> None:
    """Ensure bat .tmTheme files are linked or generated and rebuild bat cache
    when stale.
    """
    bat_themes_dir.mkdir(parents=True, exist_ok=True)
    bat_theme_file = bat_themes_dir / f"{theme['BAT_THEME_NAME']}.tmTheme"
    need_rebuild = False
    colors_dir = repo_dir / "colors"

    if colors_dir.is_dir():
        for tm_src in sorted(colors_dir.glob("*.tmTheme")):
            dst_tm = bat_themes_dir / tm_src.name
            if not dst_tm.exists():
                sync_symlink(tm_src, dst_tm)
                need_rebuild = True

    repo_tm = colors_dir / f"{theme['BAT_THEME_NAME']}.tmTheme"
    if repo_tm.is_file() and theme.get("SOURCE", "builtin") != "user":
        if not bat_theme_file.exists() or not bat_theme_file.is_symlink():
            if bat_theme_file.exists() and not bat_theme_file.is_symlink():
                bat_theme_file.unlink(missing_ok=True)
            sync_symlink(repo_tm, bat_theme_file)
            need_rebuild = True
    else:
        base_tm = (colors_dir / "Solarized-Dark-TrueColor.tmTheme").read_text(encoding="utf-8")
        atomic_write_text(bat_theme_file, generate_tmtheme_text(base_tm, theme))
        need_rebuild = True

    cache_root = get_xdg_cache_home()
    bat_cache_bin = cache_root / "bat" / "themes.bin"
    if not bat_cache_bin.is_file():
        need_rebuild = True
    else:
        try:
            cache_mtime = bat_cache_bin.stat().st_mtime
            for tm_item in bat_themes_dir.glob("*.tmTheme"):
                if tm_item.exists() and tm_item.stat().st_mtime > cache_mtime:
                    need_rebuild = True
                    break
        except OSError:
            need_rebuild = True

    if need_rebuild:
        bat_exe = shutil.which("bat") or shutil.which("batcat")
        if bat_exe:
            bat_env = os.environ.copy()
            bat_env["MISE_NOT_FOUND_AUTO_INSTALL"] = "false"
            try:
                subprocess.run(
                    [bat_exe, "cache", "--build"],
                    env=bat_env,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                    timeout=30,
                    check=False,
                )
            except (OSError, subprocess.SubprocessError):
                pass


def apply_theme(
    theme: ThemePalette,
    repo_dir: Path,
    dry_run: bool = False,
    no_live: bool = False,
) -> int:
    """Write theme state, materialize XDG configs, update bat cache, and
    broadcast reloads.
    """
    cfg_dir = get_xdg_config_home()
    state_dir = cfg_dir / "home-settings"
    active_dir = state_dir / "active"
    bat_themes_dir = cfg_dir / "bat" / "themes"
    bat_theme_file = bat_themes_dir / f"{theme['BAT_THEME_NAME']}.tmTheme"

    if dry_run:
        print(
            f"[DRY-RUN] Theme: {theme['THEME_LABEL']} "
            f"({theme['THEME_ID']}, mode={theme['THEME_MODE']}, source={theme.get('SOURCE', 'builtin')})"
        )
        print(f"[DRY-RUN] Would write active state: {state_dir / 'theme'}")
        print(f"[DRY-RUN] Would write active palette: {state_dir / 'active-theme.theme'}")
        print(f"[DRY-RUN] Would write shell environment: {state_dir / 'theme-env.sh'}")
        print(
            f"[DRY-RUN] Would write Zsh & p10k theme: "
            f"{state_dir / 'zsh-theme.zsh'}, {state_dir / 'p10k-theme.zsh'}"
        )
        print(f"[DRY-RUN] Would write Tmux theme: {state_dir / 'tmux-theme.conf'}")
        print(
            f"[DRY-RUN] Would update Ghostty config ({theme['GHOSTTY_THEME_NAME']}): "
            f"{cfg_dir / 'ghostty' / 'config'}"
        )
        print(
            f"[DRY-RUN] Would update btop config ({theme['BTOP_THEME_NAME']}): "
            f"{cfg_dir / 'btop' / 'btop.conf'}"
        )
        print(
            f"[DRY-RUN] Would update Git delta config ({theme['BAT_THEME_NAME']}): "
            f"{cfg_dir / 'git' / 'config'}"
        )
        print(
            f"[DRY-RUN] Would update Jujutsu config ({theme['THEME_LABEL']}): "
            f"{cfg_dir / 'jj' / 'config.toml'}"
        )
        print(f"[DRY-RUN] Would update tealdeer config: {cfg_dir / 'tealdeer' / 'config.toml'}")
        print(f"[DRY-RUN] Would ensure bat theme: {bat_theme_file}")
        print("[DRY-RUN] Would broadcast live reload to Tmux, Neovim RPC, and terminal OSC palette")
        return 0

    state_dir.mkdir(parents=True, exist_ok=True)
    active_dir.mkdir(parents=True, exist_ok=True)

    git_cfg_text = generate_git_config_text(theme)
    jj_cfg_text = generate_jj_config_text(theme)
    atomic_write_text(state_dir / "theme", f"{theme['THEME_ID']}\n")
    atomic_write_text(state_dir / "active-theme.theme", generate_active_theme_file_text(theme))
    atomic_write_text(state_dir / "theme-env.sh", generate_theme_env_sh(theme, repo_dir))
    atomic_write_text(state_dir / "zsh-theme.zsh", generate_zsh_theme_text(theme))
    atomic_write_text(state_dir / "p10k-theme.zsh", generate_p10k_theme_text(theme))
    atomic_write_text(state_dir / "tmux-theme.conf", generate_tmux_theme_text(theme))

    # 1. Ghostty
    _materialize_themed_app_dir(
        theme=theme,
        repo_app_dir=repo_dir / "dotfiles" / ".config" / "ghostty",
        active_app_dir=active_dir / "ghostty",
        xdg_app_dir=cfg_dir / "ghostty",
        config_filename="config",
        config_content=generate_ghostty_config_text(theme),
        theme_filename=theme["GHOSTTY_THEME_NAME"],
        theme_content=generate_ghostty_theme_text(theme),
        extra_symlink_files=("keybinds.conf",),
    )
    if sys.platform == "darwin" or os.environ.get("OS") == "macos":
        home_dir = Path(os.environ.get("HOME", str(Path.home())))
        macos_gt_dir = home_dir / "Library" / "Application Support" / "com.mitchellh.ghostty"
        macos_gt_dir.mkdir(parents=True, exist_ok=True)
        sync_symlink(cfg_dir / "ghostty" / "config", macos_gt_dir / "config")
        if (cfg_dir / "ghostty" / "keybinds.conf").exists():
            sync_symlink(cfg_dir / "ghostty" / "keybinds.conf", macos_gt_dir / "keybinds.conf")
        sync_symlink(cfg_dir / "ghostty" / "themes", macos_gt_dir / "themes")

    # 2. btop
    _materialize_themed_app_dir(
        theme=theme,
        repo_app_dir=repo_dir / "dotfiles" / ".config" / "btop",
        active_app_dir=active_dir / "btop",
        xdg_app_dir=cfg_dir / "btop",
        config_filename="btop.conf",
        config_content=generate_btop_config_text(theme, repo_dir),
        theme_filename=f"{theme['BTOP_THEME_NAME']}.theme",
        theme_content=generate_btop_theme_text(theme),
    )

    # 3. git / delta (keep cfg_dir / "git" physical for user ignore/attributes)
    active_git = active_dir / "git"
    active_git.mkdir(parents=True, exist_ok=True)
    atomic_write_text(active_git / "config", git_cfg_text)
    git_cfg_dir = cfg_dir / "git"
    if git_cfg_dir.is_symlink():
        git_cfg_dir.unlink()
    git_cfg_dir.mkdir(parents=True, exist_ok=True)
    repo_git_cfg = repo_dir / "dotfiles" / ".config" / "git" / "config"
    if theme["THEME_ID"] == "solarized-dark" and theme.get("SOURCE", "builtin") != "user" and repo_git_cfg.is_file():
        sync_symlink(repo_git_cfg, git_cfg_dir / "config")
    else:
        sync_symlink(active_git / "config", git_cfg_dir / "config")

    # 3b. jj (keep cfg_dir / "jj" physical for user conf.d/*.toml overrides)
    active_jj = active_dir / "jj"
    active_jj.mkdir(parents=True, exist_ok=True)
    atomic_write_text(active_jj / "config.toml", jj_cfg_text)
    jj_cfg_dir = cfg_dir / "jj"
    if jj_cfg_dir.is_symlink():
        jj_cfg_dir.unlink()
    jj_cfg_dir.mkdir(parents=True, exist_ok=True)
    repo_jj_cfg = repo_dir / "dotfiles" / ".config" / "jj" / "config.toml"
    if theme["THEME_ID"] == "solarized-dark" and theme.get("SOURCE", "builtin") != "user" and repo_jj_cfg.is_file():
        sync_symlink(repo_jj_cfg, jj_cfg_dir / "config.toml")
    else:
        sync_symlink(active_jj / "config.toml", jj_cfg_dir / "config.toml")

    # 4. tealdeer
    _materialize_themed_app_dir(
        theme=theme,
        repo_app_dir=repo_dir / "dotfiles" / ".config" / "tealdeer",
        active_app_dir=active_dir / "tealdeer",
        xdg_app_dir=cfg_dir / "tealdeer",
        config_filename="config.toml",
        config_content=generate_tealdeer_config_text(theme),
    )

    # 5. bat .tmTheme and cache
    _sync_bat_themes(theme, repo_dir, bat_themes_dir)

    if not no_live:
        broadcast_live_reloads(theme, state_dir, repo_dir)

    print(f"Applied theme: {theme['THEME_LABEL']} ({theme['THEME_ID']})")
    return 0

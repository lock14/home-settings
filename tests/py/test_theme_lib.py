"""Unit tests for theme_lib palette math, security escaping, atomic reload,
sync codegen, terminal helpers, preview rendering, and CLI dispatch.
"""

from __future__ import annotations

import contextlib
import datetime
import io
import os
from pathlib import Path
import plistlib
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import unittest
from unittest import mock

REPO_ROOT = Path(__file__).resolve().parents[2]
LIBEXEC_DIR = REPO_ROOT / "libexec"
if str(LIBEXEC_DIR) not in sys.path:
    sys.path.insert(0, str(LIBEXEC_DIR))

import theme_lib
from theme_lib.cli import build_usage_text, main as cli_main
from theme_lib.generators import (
    build_fzf_color_opts,
    compile_truecolor_ls_colors,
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
    ALL_COLOR_KEYS,
    CORE_COLOR_KEYS,
    SOLARIZED_DARK_DEFAULTS,
    ansi_palette_hex_list,
    blend_hex,
    compute_easter_date,
    compute_nth_weekday_date,
    compute_thanksgiving_date,
    contrast_ratio,
    create_user_theme,
    discover_builtin_themes,
    discover_themes,
    get_current_theme_slug,
    get_holiday_meta,
    get_holiday_schedule_for_year,
    get_user_themes_dirs,
    get_xdg_cache_home,
    get_xdg_config_home,
    hex_to_rgb,
    hue_difference,
    parse_theme_file,
    relative_luminance,
    resolve_holiday_rule_date,
    resolve_nearest_holiday_slug,
    resolve_single_theme,
    rgb_distance,
    rgb_semicolon,
)
from theme_lib.preview import (
    _detect_preview_color_tier,
    _probe_fzf_version,
    _use_nerd_fonts,
    format_swatch_strip,
    list_themes,
    pad_preview_line,
    render_preview,
    trunc_ansi_line,
    visible_len,
)
from theme_lib.reload import (
    _try_nvim_socket_theme_reload,
    apply_theme,
    atomic_write_bytes,
    atomic_write_text,
    discover_nvim_sockets,
    emit_live_osc_sequences,
    sync_symlink,
)
from theme_lib.sync import (
    _bash_holiday_expr,
    _vim_holiday_expr,
    sync_managed_repo_assets,
)
from theme_lib.terminals import (
    apply_macos_terminal_plist,
    format_gnome_palette_gvariant,
    gvariant_quote,
    merge_gnome_profile_list,
    run_gnome_helper_cli,
    run_macos_helper_cli,
)


def _isolated_env(base_dir: Path, extra: dict[str, str] | None = None) -> dict[str, str]:
    env = {
        "HOME": str(base_dir / "home"),
        "XDG_CONFIG_HOME": str(base_dir / "config"),
        "XDG_CACHE_HOME": str(base_dir / "cache"),
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
        "TERM": "xterm-256color",
        "COLORTERM": "truecolor",
        "TMUX": "",
        "TMUX_PANE": "",
        "THEME_LIVE_NVIM": "0",
        "THEME_UPDATE_TERMINAL_PROFILE": "0",
    }
    if extra:
        env.update(extra)
    return env


class TestThemePackageExports(unittest.TestCase):
    def test_lazy_exports_and_invalid_attribute(self) -> None:
        self.assertIs(theme_lib.apply_theme, apply_theme)
        self.assertIs(theme_lib.sync_managed_repo_assets, sync_managed_repo_assets)
        self.assertIs(theme_lib.render_preview, render_preview)
        self.assertIs(theme_lib.main, cli_main)
        with self.assertRaises(AttributeError):
            _ = getattr(theme_lib, "nonexistent_export_symbol")


class TestThemePalette(unittest.TestCase):
    def test_hex_and_luminance_math(self) -> None:
        self.assertEqual(hex_to_rgb("#002B36"), (0, 43, 54))
        self.assertEqual(rgb_semicolon("#2AA198"), "42;161;152")
        self.assertAlmostEqual(relative_luminance("#000000"), 0.0, places=5)
        self.assertAlmostEqual(relative_luminance("#FFFFFF"), 1.0, places=5)
        self.assertAlmostEqual(contrast_ratio("#000000", "#FFFFFF"), 21.0, places=2)
        self.assertEqual(blend_hex("#000000", "#FFFFFF", 0.0), "#FFFFFF")
        self.assertEqual(blend_hex("#000000", "#FFFFFF", 1.0), "#000000")
        self.assertGreater(rgb_distance("#FF0000", "#0000FF"), 100.0)
        self.assertAlmostEqual(hue_difference("#FF0000", "#00FF00"), 120.0, places=1)
        self.assertEqual(len(ansi_palette_hex_list(SOLARIZED_DARK_DEFAULTS, lowercase=True)), 16)

    def test_all_builtin_themes_complete_and_readable(self) -> None:
        themes = discover_builtin_themes(REPO_ROOT)
        self.assertGreaterEqual(len(themes), 22)
        self.assertIn("solarized-dark", themes)
        for slug, theme in themes.items():
            for key in ALL_COLOR_KEYS:
                self.assertIn(key, theme, f"{slug} missing {key}")
                self.assertRegex(theme[key], r"^#[0-9A-Fa-f]{6}$", f"{slug}.{key}")
            ratio = contrast_ratio(theme["BASE03"], theme["BASE0"])
            self.assertGreaterEqual(ratio, 4.0, f"{slug} BASE0/BASE03 contrast {ratio:.2f} too low")

    def test_holiday_calendar_dates_and_leap_clamping(self) -> None:
        self.assertEqual(compute_easter_date(2026), datetime.date(2026, 4, 5))
        self.assertEqual(compute_thanksgiving_date(2026), datetime.date(2026, 11, 26))
        self.assertEqual(compute_nth_weekday_date(2026, 5, -1, 0), datetime.date(2026, 5, 25))
        self.assertEqual(resolve_holiday_rule_date("02-29", 2024), datetime.date(2024, 2, 29))
        self.assertEqual(resolve_holiday_rule_date("02-29", 2026), datetime.date(2026, 2, 28))
        self.assertEqual(resolve_holiday_rule_date("nth-weekday:11:4:3", 2026), datetime.date(2026, 11, 26))
        with self.assertRaises(ValueError):
            resolve_holiday_rule_date("invalid-rule", 2026)
        with self.assertRaises(ValueError):
            compute_nth_weekday_date(2026, 1, 9, 0)

        themes = discover_builtin_themes(REPO_ROOT)
        slug = resolve_nearest_holiday_slug(today=datetime.date(2026, 10, 31), themes=themes)
        self.assertEqual(slug, "halloween")
        self.assertEqual(len(get_holiday_schedule_for_year(2026, themes)), 8)
        meta = get_holiday_meta(themes["halloween"])
        self.assertIsNotNone(meta)
        assert meta is not None
        self.assertTrue(meta["icon"])
        self.assertIsNone(get_holiday_meta(themes["solarized-dark"]))

    def test_slug_validation_and_malformed_user_theme_recovery(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            t = Path(tmp)
            env = _isolated_env(t)
            cfg_dir = Path(env["XDG_CONFIG_HOME"])
            themes_dir = cfg_dir / "themes"
            themes_dir.mkdir(parents=True)

            bad_id = themes_dir / "bad-id.theme"
            bad_id.write_text('THEME_ID="../evil"\nBASE03="#101820"\n', encoding="utf-8")
            with self.assertRaises(ValueError):
                parse_theme_file(bad_id, source="user")

            bad_bat = themes_dir / "bad-bat.theme"
            bad_bat.write_text('THEME_ID="bad-bat"\nBAT_THEME_NAME="../../evil"\n', encoding="utf-8")
            with self.assertRaises(ValueError):
                parse_theme_file(bad_bat, source="user")

            bad_kv = themes_dir / "corrupt.conf"
            bad_kv.write_text("NOT_A_KEY_VALUE_LINE\n", encoding="utf-8")

            good_theme = themes_dir / "ocean-night.theme"
            good_theme.write_text('THEME_ID="ocean-night"\nBASE03="#112233"\n', encoding="utf-8")

            stderr_buf = io.StringIO()
            with mock.patch.dict(os.environ, env, clear=False), contextlib.redirect_stderr(stderr_buf):
                discovered = discover_themes(REPO_ROOT)
                resolved_good = resolve_single_theme(REPO_ROOT, "ocean-night")
                resolved_default = resolve_single_theme(REPO_ROOT, "")

            self.assertIn("solarized-dark", discovered)
            self.assertIn("ocean-night", discovered)
            self.assertNotIn("bad-id", discovered)
            self.assertIn("skipping malformed user theme", stderr_buf.getvalue())
            self.assertEqual(resolved_good["BASE03"], "#112233")
            self.assertEqual(resolved_default["THEME_ID"], "solarized-dark")

            with mock.patch.dict(os.environ, env, clear=False):
                with self.assertRaises(ValueError):
                    resolve_single_theme(REPO_ROOT, "does-not-exist-xyz")

    def test_xdg_helpers_current_slug_and_create_user_theme(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            t = Path(tmp)
            env = _isolated_env(t, {"XDG_CONFIG_HOME": "", "XDG_CACHE_HOME": ""})
            with mock.patch.dict(os.environ, env, clear=False):
                self.assertEqual(get_xdg_config_home(), Path(env["HOME"]) / ".config")
                self.assertEqual(get_xdg_cache_home(), Path(env["HOME"]) / ".cache")
                dirs = get_user_themes_dirs()
                self.assertEqual(dirs[0], Path(env["HOME"]) / ".config" / "themes")

            env2 = _isolated_env(t)
            with mock.patch.dict(os.environ, env2, clear=False):
                themes = discover_themes(REPO_ROOT)
                self.assertEqual(get_current_theme_slug(themes), "solarized-dark")
                state_dir = Path(env2["XDG_CONFIG_HOME"]) / "home-settings"
                state_dir.mkdir(parents=True)
                (state_dir / "theme").write_text("nord\n", encoding="utf-8")
                self.assertEqual(get_current_theme_slug(themes), "nord")

                stdout_buf = io.StringIO()
                stderr_buf = io.StringIO()
                with contextlib.redirect_stdout(stdout_buf), contextlib.redirect_stderr(stderr_buf):
                    rc_ok = create_user_theme("my-cobalt", "nord", themes)
                    rc_dup = create_user_theme("my-cobalt", "nord", themes, force=False)
                    rc_force = create_user_theme("my-cobalt", "nord", themes, force=True)
                    rc_bad_name = create_user_theme("../bad", "nord", themes)
                    rc_bad_base = create_user_theme("my-cobalt-2", "missing-base", themes)
                self.assertEqual(rc_ok, 0)
                self.assertEqual(rc_dup, 1)
                self.assertEqual(rc_force, 0)
                self.assertEqual(rc_bad_name, 1)
                self.assertEqual(rc_bad_base, 1)
                created_path = Path(env2["XDG_CONFIG_HOME"]) / "themes" / "my-cobalt.theme"
                self.assertTrue(created_path.is_file())


class TestThemeGenerators(unittest.TestCase):
    def test_generators_include_core_palette_values(self) -> None:
        themes = discover_builtin_themes(REPO_ROOT)
        sol = themes["solarized-dark"]
        fzf_opts = build_fzf_color_opts(sol)
        self.assertIn(f"bg:{sol['BASE03']}", fzf_opts)
        self.assertIn(f"fg:{sol['BASE0']}", fzf_opts)
        self.assertIn("border:", build_fzf_color_opts(sol, include_layout=False, include_label_colors=False))

        ghostty = generate_ghostty_theme_text(sol)
        self.assertIn(f"background = {sol['BASE03'].lower()}", ghostty)
        self.assertIn("palette = 0=", ghostty)
        self.assertIn('config-file = keybinds.conf', generate_ghostty_config_text(sol))

        btop_theme = generate_btop_theme_text(sol)
        self.assertIn(sol["BASE03"].lower(), btop_theme)
        self.assertIn('color_theme = "solarized_dark"', generate_btop_config_text(sol, REPO_ROOT))
        self.assertIn('color_theme = "solarized_dark"', generate_btop_config_text(sol, None))

        git_cfg = generate_git_config_text(themes["christmas"])
        self.assertIn("syntax-theme = Christmas-TrueColor", git_cfg)
        self.assertIn("light = false", git_cfg)
        self.assertIn("light = true", generate_git_config_text(themes["solarized-light"]))

        jj_cfg = generate_jj_config_text(sol)
        self.assertIn("colocate = true", jj_cfg)
        self.assertIn('diff-formatter = ":git"', jj_cfg)
        self.assertIn('pager = "delta"', jj_cfg)
        self.assertNotIn("bold = true", jj_cfg)
        self.assertEqual(
            jj_cfg,
            (REPO_ROOT / "dotfiles" / ".config" / "jj" / "config.toml").read_text(encoding="utf-8"),
        )
        for slug in ("solarized-light", "christmas"):
            rendered = generate_jj_config_text(themes[slug])
            self.assertNotIn("bold = true", rendered)
            if sys.version_info >= (3, 11):
                import tomllib

                parsed = tomllib.loads(rendered)
                self.assertTrue(parsed["git"]["colocate"])
                self.assertFalse(parsed["colors"]["working_copy"]["bold"])

        tealdeer_cfg = generate_tealdeer_config_text(sol)
        self.assertIn("[style.description]", tealdeer_cfg)

        tmux = generate_tmux_theme_text(themes["halloween"])
        self.assertIn(themes["halloween"]["BASE02"], tmux)
        self.assertIn("🎃", tmux)

        active = generate_active_theme_file_text(sol)
        for key in CORE_COLOR_KEYS:
            self.assertIn(f'{key}="{sol[key]}"', active)
        self.assertEqual(sol["BASE03"], SOLARIZED_DARK_DEFAULTS["BASE03"])

        ls_colors = compile_truecolor_ls_colors(sol, REPO_ROOT)
        self.assertIn("di=38;2;", ls_colors)
        self.assertIn("di=38;2;", compile_truecolor_ls_colors(sol, None))

        base_tm = (REPO_ROOT / "colors" / "Solarized-Dark-TrueColor.tmTheme").read_text(encoding="utf-8")
        nord_tm = generate_tmtheme_text(base_tm, themes["nord"])
        self.assertIn("<string>Nord-TrueColor</string>", nord_tm)

    def test_shell_injection_escaping_and_zsh_rematchpcre_scoping(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            pwn_file = Path(tmp) / "pwned"
            malicious = dict(SOLARIZED_DARK_DEFAULTS)
            malicious.update(
                {
                    "THEME_ID": "evil-test",
                    "THEME_LABEL": f'Bad"; touch {pwn_file}; #$(touch {pwn_file})',
                    "THEME_DESCRIPTION": f"Desc'$(touch {pwn_file})`touch {pwn_file}`\nInject=1",
                    "BAT_THEME_NAME": f'Evil"$(touch {pwn_file})`touch {pwn_file}`',
                    "BTOP_THEME_NAME": 'evil"name',
                    "GHOSTTY_THEME_NAME": 'Evil"Ghostty',
                    "HOLIDAY_ICON": f"'; touch {pwn_file}; #",
                }
            )
            env_sh = generate_theme_env_sh(malicious, REPO_ROOT)  # type: ignore[arg-type]
            active_txt = generate_active_theme_file_text(malicious)  # type: ignore[arg-type]
            p10k_txt = generate_p10k_theme_text(malicious)  # type: ignore[arg-type]
            zsh_txt = generate_zsh_theme_text(malicious)  # type: ignore[arg-type]

            res = subprocess.run(
                [
                    "bash",
                    "-c",
                    'set -euo pipefail; eval "$1"; printf "%s|%s|%s" "$HOME_SETTINGS_THEME" "$BAT_THEME" "$_HS_PROMPT_OS_ICON"',
                    "_",
                    env_sh,
                ],
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
                check=True,
            )
            self.assertFalse(pwn_file.exists(), "Shell injection executed during theme-env.sh evaluation!")
            self.assertIn(malicious["BAT_THEME_NAME"], res.stdout)
            self.assertIn(malicious["HOLIDAY_ICON"], res.stdout)
            self.assertNotIn("\nInject=1", active_txt)

            # Verify p10k-theme.zsh and zsh-theme.zsh do not leak rematchpcre globally
            self.assertNotRegex(zsh_txt, r"(?m)^\s*setopt\s+rematchpcre\b")
            self.assertIn("emulate -L zsh", zsh_txt)
            self.assertIn("setopt extendedglob rematchpcre", zsh_txt)
            if shutil.which("zsh"):
                for name, script_txt in (("zsh-theme.zsh", zsh_txt), ("p10k-theme.zsh", p10k_txt)):
                    chk = subprocess.run(
                        ["zsh", "-n"],
                        input=script_txt,
                        text=True,
                        stdout=subprocess.PIPE,
                        stderr=subprocess.PIPE,
                        check=False,
                    )
                    self.assertEqual(chk.returncode, 0, f"{name} failed zsh -n: {chk.stderr}")

            # Verify XML escaping in .tmTheme
            base_tm = (REPO_ROOT / "colors" / "Solarized-Dark-TrueColor.tmTheme").read_text(encoding="utf-8")
            tm_out = generate_tmtheme_text(base_tm, {**SOLARIZED_DARK_DEFAULTS, "BAT_THEME_NAME": "A<B>&C"})
            self.assertIn("<string>A&lt;B&gt;&amp;C</string>", tm_out)


class TestThemeReload(unittest.TestCase):
    def test_atomic_write_and_sync_symlink(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            t = Path(tmp)
            target = t / "sub" / "state.txt"
            atomic_write_text(target, "first\n")
            self.assertEqual(target.read_text(encoding="utf-8"), "first\n")

            src1 = t / "src1"
            src2 = t / "src2"
            src1.write_text("one", encoding="utf-8")
            src2.write_text("two", encoding="utf-8")

            link = t / "link"
            sync_symlink(src1, link)
            self.assertTrue(link.is_symlink())
            self.assertEqual(link.resolve(), src1.resolve())

            sync_symlink(src2, link)
            self.assertTrue(link.is_symlink())
            self.assertEqual(link.resolve(), src2.resolve())
            self.assertEqual([p.name for p in t.glob(".link.tmp.*")], [])

            phys_dir = t / "phys"
            phys_dir.mkdir()
            (phys_dir / "keep.txt").write_text("user", encoding="utf-8")
            sync_symlink(src1, phys_dir)
            self.assertTrue(phys_dir.is_symlink())
            baks = list(t.glob("phys.bak.*"))
            self.assertEqual(len(baks), 1)
            self.assertTrue((baks[0] / "keep.txt").is_file())

    def test_nvim_socket_rpc_response_validation(self) -> None:
        def _run_mock_server(payload: bytes, chunked: bool = False) -> bool:
            with tempfile.TemporaryDirectory() as tmp:
                sock_path = Path(tmp) / "nvim.sock"
                srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
                srv.bind(str(sock_path))
                srv.listen(1)

                def _serve() -> None:
                    conn, _ = srv.accept()
                    with conn:
                        try:
                            _ = conn.recv(4096)
                            if chunked:
                                for idx in range(len(payload)):
                                    conn.sendall(payload[idx : idx + 1])
                            else:
                                conn.sendall(payload)
                        except (BrokenPipeError, ConnectionResetError):
                            pass

                th = threading.Thread(target=_serve, daemon=True)
                th.start()
                try:
                    return _try_nvim_socket_theme_reload(sock_path, timeout=1.0)
                finally:
                    th.join(timeout=1.0)
                    srv.close()

        # [1, 1, nil, "nord"] -> success
        self.assertTrue(_run_mock_server(b"\x94\x01\x01\xc0\xa4nord"))
        # Fragmented single-byte writes -> success
        self.assertTrue(_run_mock_server(b"\x94\x01\x01\xc0\xa4nord", chunked=True))
        # [1, 1, "err", nil] -> error array must return False
        self.assertFalse(_run_mock_server(b"\x94\x01\x01\xa3err\xc0"))
        # Wrong msgid [1, 2, nil, "nord"] -> must return False
        self.assertFalse(_run_mock_server(b"\x94\x01\x02\xc0\xa4nord"))
        # Empty / truncated -> must return False
        self.assertFalse(_run_mock_server(b"\x94\x01\x01"))
        # Missing socket -> False
        self.assertFalse(_try_nvim_socket_theme_reload(Path("/nonexistent/nvim.sock"), timeout=0.2))

    def test_apply_theme_honors_user_solarized_dark_override_and_empty_xdg_cache(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            t = Path(tmp)
            env = _isolated_env(t, {"XDG_CACHE_HOME": ""})
            cfg_dir = Path(env["XDG_CONFIG_HOME"])
            themes_dir = cfg_dir / "themes"
            themes_dir.mkdir(parents=True)
            (themes_dir / "solarized-dark.theme").write_text(
                'THEME_ID="solarized-dark"\nTHEME_LABEL="Custom Solarized"\nBASE03="#010203"\n',
                encoding="utf-8",
            )
            with mock.patch.dict(os.environ, env, clear=False), mock.patch(
                "theme_lib.reload.shutil.which", return_value=None
            ):
                themes = discover_themes(REPO_ROOT)
                sol_user = themes["solarized-dark"]
                self.assertEqual(sol_user.get("SOURCE", "builtin"), "user")
                stdout_buf = io.StringIO()
                with contextlib.redirect_stdout(stdout_buf):
                    rc_dry = apply_theme(sol_user, REPO_ROOT, dry_run=True, no_live=True)
                    rc_live = apply_theme(sol_user, REPO_ROOT, dry_run=False, no_live=True)
                self.assertEqual(rc_dry, 0)
                self.assertEqual(rc_live, 0)

            active_dir = cfg_dir / "home-settings" / "active"
            self.assertEqual((cfg_dir / "ghostty").resolve(), (active_dir / "ghostty").resolve())
            self.assertEqual((cfg_dir / "btop").resolve(), (active_dir / "btop").resolve())
            self.assertEqual((cfg_dir / "tealdeer").resolve(), (active_dir / "tealdeer").resolve())
            self.assertEqual((cfg_dir / "git" / "config").resolve(), (active_dir / "git" / "config").resolve())
            self.assertIn("#010203", (cfg_dir / "ghostty" / "config").read_text(encoding="utf-8"))
            self.assertFalse((Path.cwd() / "bat" / "themes.bin").exists())

    def test_osc_sequences_and_socket_discovery(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            t = Path(tmp)
            sock_dir = t / "socks"
            sock_dir.mkdir()
            s1 = sock_dir / "nvim.123.0"
            s1.write_text("", encoding="utf-8")
            with mock.patch.dict(os.environ, {"THEME_NVIM_SOCKET_DIR": str(sock_dir)}, clear=False):
                self.assertEqual(discover_nvim_sockets(), [s1])

            buf = io.StringIO()
            with mock.patch.dict(
                os.environ,
                {"THEME_FORCE_OSC": "1", "NO_COLOR": "", "TERM": "xterm-256color", "TMUX": "%1"},
                clear=False,
            ), contextlib.redirect_stdout(buf):
                emit_live_osc_sequences(SOLARIZED_DARK_DEFAULTS)
            self.assertIn("\033Ptmux;", buf.getvalue())

            buf_no = io.StringIO()
            with mock.patch.dict(
                os.environ, {"THEME_FORCE_OSC": "1", "NO_COLOR": "1"}, clear=False
            ), contextlib.redirect_stdout(buf_no):
                emit_live_osc_sequences(SOLARIZED_DARK_DEFAULTS)
            self.assertEqual(buf_no.getvalue(), "")

    def test_broadcast_live_reloads_and_bat_rebuild(self) -> None:
        from theme_lib.reload import broadcast_live_reloads

        with tempfile.TemporaryDirectory() as tmp:
            t = Path(tmp)
            env = _isolated_env(t, {"TMUX": "/tmp/tmux-test,1,0", "THEME_LIVE_NVIM": "1"})
            cfg_dir = Path(env["XDG_CONFIG_HOME"])
            state_dir = cfg_dir / "home-settings"
            state_dir.mkdir(parents=True)
            (state_dir / "tmux-theme.conf").write_text("# tmux\n", encoding="utf-8")
            (Path(env["HOME"]) / ".tmux.conf").parent.mkdir(parents=True, exist_ok=True)
            (Path(env["HOME"]) / ".tmux.conf").write_text("# tmux conf\n", encoding="utf-8")
            sock_dir = t / "socks"
            sock_dir.mkdir()
            sock_path = sock_dir / "nvim.99.0"
            srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            srv.bind(str(sock_path))
            srv.listen(1)
            env["THEME_NVIM_SOCKET_DIR"] = str(sock_dir)
            env["THEME_UPDATE_TERMINAL_PROFILE"] = "1"
            calls: list[list[str]] = []

            def _fake_run(cmd, **kwargs):
                calls.append(list(cmd))
                return subprocess.CompletedProcess(cmd, 0, stdout="1\tdefault\n", stderr="")

            with mock.patch.dict(os.environ, env, clear=False), mock.patch(
                "theme_lib.reload.shutil.which", return_value="/usr/bin/mock"
            ), mock.patch("theme_lib.reload.subprocess.run", side_effect=_fake_run), mock.patch(
                "theme_lib.reload._try_nvim_socket_theme_reload", return_value=False
            ), contextlib.redirect_stdout(io.StringIO()):
                broadcast_live_reloads(SOLARIZED_DARK_DEFAULTS, state_dir, REPO_ROOT)
            srv.close()
            self.assertTrue(any(c[0] == "tmux" for c in calls))
            self.assertTrue(any(c[0] == "nvim" for c in calls))
            self.assertTrue(any(c[0] == "pkill" for c in calls))

            # Also cover discover_nvim_sockets fallback paths
            with mock.patch.dict(
                os.environ,
                {
                    "THEME_NVIM_SOCKET_DIR": "",
                    "THEME_TMP_DIR": str(t),
                    "NVIM_IDE_SOCKET": str(t / "ide.sock"),
                    "XDG_RUNTIME_DIR": str(t),
                },
                clear=False,
            ):
                socks = discover_nvim_sockets()
                self.assertIn(t / "ide.sock", socks)


class TestThemeSyncAndTerminals(unittest.TestCase):
    def test_sync_check_no_drift_and_leap_codegen(self) -> None:
        self.assertEqual(sync_managed_repo_assets(REPO_ROOT, check_only=True), [])
        vim_expr = _vim_holiday_expr("02-29")
        bash_expr = _bash_holiday_expr("02-29")
        self.assertIn("229 : 228", vim_expr)
        self.assertIn("229 : 228", bash_expr)

        res = subprocess.run(
            ["bash", "-c", f'cy=2024; echo "{bash_expr}"; cy=2026; echo "{bash_expr}"'],
            stdout=subprocess.PIPE,
            text=True,
            check=True,
        )
        self.assertEqual(res.stdout.splitlines(), ["20240229", "20260228"])

    def test_sync_in_temp_repo_detects_drift_and_prunes(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp) / "repo"
            shutil.copytree(REPO_ROOT / "colors", repo / "colors")
            shutil.copytree(REPO_ROOT / "dotfiles" / ".config" / "btop", repo / "dotfiles" / ".config" / "btop")
            shutil.copytree(REPO_ROOT / "dotfiles" / ".config" / "ghostty", repo / "dotfiles" / ".config" / "ghostty")
            shutil.copy2(REPO_ROOT / "dotfiles" / ".vimrc", repo / "dotfiles" / ".vimrc")
            (repo / "dotfiles" / ".dir-colors").mkdir(parents=True)
            shutil.copy2(
                REPO_ROOT / "dotfiles" / ".dir-colors" / "dircolors",
                repo / "dotfiles" / ".dir-colors" / "dircolors",
            )
            (repo / "dotfiles" / ".config" / "shell").mkdir(parents=True)
            shutil.copy2(
                REPO_ROOT / "dotfiles" / ".config" / "shell" / "bash-palette.sh",
                repo / "dotfiles" / ".config" / "shell" / "bash-palette.sh",
            )
            shutil.copy2(
                REPO_ROOT / "dotfiles" / ".config" / "shell" / "bash-theme-cli.sh",
                repo / "dotfiles" / ".config" / "shell" / "bash-theme-cli.sh",
            )
            shutil.copy2(REPO_ROOT / "dotfiles" / ".zsh-completions", repo / "dotfiles" / ".zsh-completions")
            shutil.copy2(REPO_ROOT / "README.md", repo / "README.md")
            (repo / "docs").mkdir()
            shutil.copy2(REPO_ROOT / "docs" / "customization.md", repo / "docs" / "customization.md")
            shutil.copy2(REPO_ROOT / "docs" / "color-architecture.md", repo / "docs" / "color-architecture.md")

            orphan = repo / "colors" / "Orphan-Theme-TrueColor.tmTheme"
            orphan.write_text("orphan", encoding="utf-8")
            drift = sync_managed_repo_assets(repo, check_only=True)
            self.assertIn("colors/Orphan-Theme-TrueColor.tmTheme (orphaned)", drift)
            sync_managed_repo_assets(repo, check_only=False)
            self.assertFalse(orphan.exists())
            self.assertEqual(sync_managed_repo_assets(repo, check_only=True), [])

            bp_path = repo / "dotfiles" / ".config" / "shell" / "bash-palette.sh"
            bp_orig = bp_path.read_text(encoding="utf-8")
            bp_drifted = re.sub(r'_HS_ANSI_LS_COLORS="[^"]*"', '_HS_ANSI_LS_COLORS="drifted=1:"', bp_orig, count=1)
            bp_path.write_text(bp_drifted, encoding="utf-8")
            self.assertIn("dotfiles/.config/shell/bash-palette.sh", sync_managed_repo_assets(repo, check_only=True))
            sync_managed_repo_assets(repo, check_only=False)
            self.assertEqual(sync_managed_repo_assets(repo, check_only=True), [])

    def test_gnome_and_macos_terminal_helpers(self) -> None:
        self.assertEqual(gvariant_quote('A"B\\Cé'), '"A\\"B\\\\C\\u00e9"')
        self.assertTrue(format_gnome_palette_gvariant(SOLARIZED_DARK_DEFAULTS).startswith("['#073642'"))
        self.assertEqual(merge_gnome_profile_list("['legacy', 'u1']", "legacy", "fac", "u2"), "['u1', 'u2']")

        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            rc = run_gnome_helper_cli(["resolve", str(REPO_ROOT), "nord"])
            rc_merge = run_gnome_helper_cli(["merge-list", "['a','legacy']", "legacy", "fac", "b"])
        self.assertEqual(rc, 0)
        self.assertEqual(rc_merge, 0)
        self.assertIn("Nord\0", out.getvalue())
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(run_gnome_helper_cli([]), 1)
            self.assertEqual(run_gnome_helper_cli(["unknown"]), 1)
            self.assertEqual(run_gnome_helper_cli(["resolve", str(REPO_ROOT), "missing-xyz"]), 1)

        with tempfile.TemporaryDirectory() as tmp:
            plist_path = Path(tmp) / "com.apple.Terminal.plist"
            with plist_path.open("wb") as plist_fh:
                plistlib.dump({"Window Settings": {"Keep": {"name": "Keep"}}}, plist_fh)
            template = REPO_ROOT / "colors" / "Solarized-Dark.terminal"
            exported_bytes = plistlib.dumps({"Window Settings": {"FromDefaults": {"name": "FromDefaults"}}})
            with mock.patch("theme_lib.terminals.shutil.which", return_value=None):
                apply_macos_terminal_plist(SOLARIZED_DARK_DEFAULTS, plist_path, template)
            with mock.patch("theme_lib.terminals.shutil.which", return_value="/usr/bin/defaults"), mock.patch(
                "theme_lib.terminals.subprocess.run",
                return_value=subprocess.CompletedProcess(["defaults"], 0, stdout=exported_bytes, stderr=b""),
            ):
                with contextlib.redirect_stdout(io.StringIO()):
                    rc_val = run_macos_helper_cli(["validate", str(REPO_ROOT), "nord", str(plist_path), str(template)])
                    rc_osa = run_macos_helper_cli(["osascript", str(REPO_ROOT), "nord", str(plist_path), str(template)])
                    rc_apply = run_macos_helper_cli(
                        ["apply", str(REPO_ROOT), "nord", str(plist_path), str(template)]
                    )
                with contextlib.redirect_stderr(io.StringIO()):
                    self.assertEqual(run_macos_helper_cli(["short"]), 1)
                    self.assertEqual(run_macos_helper_cli(["bad", str(REPO_ROOT), "nord", str(plist_path), str(template)]), 1)
            self.assertEqual(rc_val, 0)
            self.assertEqual(rc_osa, 0)
            self.assertEqual(rc_apply, 0)
            loaded = plistlib.loads(plist_path.read_bytes())
            self.assertIn("FromDefaults", loaded["Window Settings"])
            self.assertIn("Nord", loaded["Window Settings"])
            self.assertEqual(loaded["Default Window Settings"], "Nord")
            self.assertEqual([p.name for p in Path(tmp).glob("*.tmp.*")], [])


class TestThemePreviewAndCli(unittest.TestCase):
    def test_preview_helpers_and_render_modes(self) -> None:
        themes = discover_builtin_themes(REPO_ROOT)
        self.assertEqual(visible_len("\033[38;2;1;2;3mabc\033[0m"), 3)
        self.assertEqual(trunc_ansi_line("abcdef", 4), "abc…")
        self.assertEqual(visible_len(pad_preview_line("hi", "", 20)), 20)
        self.assertIn("\033[38;2;", format_swatch_strip(themes["nord"]))

        with mock.patch.dict(os.environ, {"IDE_NERD_FONTS": "0", "NO_COLOR": "1", "TERM": "dumb"}, clear=False):
            self.assertFalse(_use_nerd_fonts())
            self.assertEqual(_detect_preview_color_tier(), "nocolor")
            self.assertEqual(_probe_fzf_version("/bin/true"), None)

        with mock.patch.dict(os.environ, {"THEME_FZF_VERSION": "0.55.0"}, clear=False):
            self.assertEqual(_probe_fzf_version("/bin/true"), (0, 55))

        for env_ovr, slug, _cols in (
            ({"NO_COLOR": "", "TERM": "xterm-256color", "FZF_PREVIEW_COLUMNS": "94", "FZF_PREVIEW_LINES": "30"}, "halloween", 94),
            ({"NO_COLOR": "", "TERM": "xterm-256color", "FZF_PREVIEW_COLUMNS": "72", "FZF_PREVIEW_LINES": "26"}, "nord", 72),
            ({"NO_COLOR": "1", "TERM": "dumb", "FZF_PREVIEW_COLUMNS": "52", "FZF_PREVIEW_LINES": "24"}, "nord", 52),
        ):
            buf = io.StringIO()
            with mock.patch.dict(os.environ, env_ovr, clear=False), contextlib.redirect_stdout(buf):
                self.assertEqual(render_preview(themes[slug]), 0)
            self.assertIn(themes[slug]["THEME_LABEL"], buf.getvalue())

        list_buf = io.StringIO()
        with mock.patch.dict(os.environ, {"THEME_LIST_COLUMNS": "80"}, clear=False), mock.patch.object(
            sys.stdout, "isatty", return_value=True
        ), contextlib.redirect_stdout(list_buf):
            self.assertEqual(list_themes(themes, "nord", plain=False), 0)
            self.assertEqual(list_themes(themes, "nord", plain=True), 0)
        self.assertIn("* nord", list_buf.getvalue())

        from theme_lib.preview import run_fzf_picker

        with tempfile.TemporaryDirectory() as tmp:
            env = _isolated_env(Path(tmp), {"COLUMNS": "100", "THEME_FZF_VERSION": "0.55.0"})
            with mock.patch.dict(os.environ, env, clear=False), mock.patch(
                "theme_lib.preview.shutil.which", return_value="/usr/bin/fzf"
            ), mock.patch(
                "theme_lib.preview.subprocess.run",
                return_value=subprocess.CompletedProcess(["fzf"], 0, stdout="nord  (active)\n", stderr=""),
            ), contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(run_fzf_picker(themes, "solarized-dark", REPO_ROOT, dry_run=True, no_live=True), 0)
            with mock.patch.dict(os.environ, env, clear=False), mock.patch(
                "theme_lib.preview.shutil.which", return_value=None
            ), contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(run_fzf_picker(themes, "solarized-dark", REPO_ROOT), 0)

    def test_cli_entrypoints(self) -> None:
        self.assertIn("solarized-dark", build_usage_text(REPO_ROOT))
        with tempfile.TemporaryDirectory() as tmp:
            env = _isolated_env(Path(tmp))
            with mock.patch.dict(os.environ, env, clear=False):
                for argv in (
                    [str(REPO_ROOT), "--help"],
                    [str(REPO_ROOT), "--path"],
                    [str(REPO_ROOT), "--check-assets"],
                    [str(REPO_ROOT), "--list", "--plain"],
                    [str(REPO_ROOT), "--current"],
                    [str(REPO_ROOT), "--preview=nord"],
                    [str(REPO_ROOT), "--env", "nord"],
                    [str(REPO_ROOT), "--dry-run", "nord"],
                    [str(REPO_ROOT), "--set=nord", "--no-live"],
                    [str(REPO_ROOT), "--set", "nord", "--no-live"],
                    [str(REPO_ROOT), "--holiday", "--dry-run"],
                    [str(REPO_ROOT), "--dry-run"],
                    [str(REPO_ROOT), "--create", "cli-custom", "--from=nord"],
                    [str(REPO_ROOT), "--no-live", "--", "nord"],
                ):
                    out = io.StringIO()
                    with contextlib.redirect_stdout(out):
                        rc = cli_main(argv)
                    self.assertEqual(rc, 0, f"CLI failed for {argv}: {out.getvalue()}")

                err = io.StringIO()
                with contextlib.redirect_stderr(err):
                    self.assertEqual(cli_main([str(REPO_ROOT), "--unknown-flag"]), 1)
                    self.assertEqual(cli_main([str(REPO_ROOT), "--set", "no-such-theme"]), 1)
                    self.assertEqual(cli_main([str(REPO_ROOT), "--set="]), 1)
                    self.assertEqual(cli_main([str(REPO_ROOT), "--set"]), 1)
                    self.assertEqual(cli_main([str(REPO_ROOT), ""]), 1)
                    self.assertEqual(cli_main([str(REPO_ROOT), "nord", "extra"]), 1)
                    self.assertEqual(cli_main([str(REPO_ROOT), "--env", "missing-theme"]), 1)

    def test_security_and_precedence_regressions(self) -> None:
        from theme_lib.generators import generate_ghostty_config_text, generate_p10k_theme_text, generate_tmux_theme_text
        from theme_lib.palette import create_user_theme, discover_themes

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            high_dir = tmp_path / "high"
            low_dir = tmp_path / "cfg" / "home-settings" / "themes"
            high_dir.mkdir(parents=True)
            low_dir.mkdir(parents=True)
            env = _isolated_env(tmp_path)
            env["HOME_SETTINGS_USER_THEMES_DIR"] = str(high_dir)
            base_theme = (REPO_ROOT / "colors" / "themes" / "nord.theme").read_text(encoding="utf-8")
            (high_dir / "prio.theme").write_text(
                base_theme.replace('THEME_ID="nord"', 'THEME_ID="prio"').replace(
                    'THEME_LABEL="Nord"', 'THEME_LABEL="High Prio"'
                ),
                encoding="utf-8",
            )
            (low_dir / "prio.theme").write_text(
                base_theme.replace('THEME_ID="nord"', 'THEME_ID="prio"').replace(
                    'THEME_LABEL="Nord"', 'THEME_LABEL="Low Prio"'
                ),
                encoding="utf-8",
            )
            with mock.patch.dict(os.environ, env, clear=False):
                themes = discover_themes(REPO_ROOT)
                self.assertEqual(themes["prio"]["THEME_LABEL"], "High Prio")
                err = io.StringIO()
                with contextlib.redirect_stderr(err):
                    self.assertEqual(create_user_theme("active-theme", "nord", themes), 1)
                out = io.StringIO()
                with contextlib.redirect_stdout(out):
                    self.assertEqual(cli_main([str(REPO_ROOT), "--dry-run=nord"]), 0)
                self.assertFalse((tmp_path / "cfg" / "home-settings" / "theme").exists())

            mal = dict(themes["nord"])
            mal["HOLIDAY_ICON"] = "$(id)`x`\x1b]52;c;AAAA\x07#[fg=red]★"
            mal["HOLIDAY_BADGE"] = "#(id)★"
            mal["HOLIDAY_SLUG"] = "test-holiday"
            env_sh = generate_theme_env_sh(mal, REPO_ROOT)  # type: ignore[arg-type]
            p10k_zsh = generate_p10k_theme_text(mal)  # type: ignore[arg-type]
            tmux_conf = generate_tmux_theme_text(mal)  # type: ignore[arg-type]
            ghostty_cfg = generate_ghostty_config_text(mal)  # type: ignore[arg-type]
            self.assertNotIn("$(id)", env_sh)
            self.assertNotIn("$(id)", p10k_zsh)
            self.assertNotIn("\x1b]", env_sh)
            self.assertNotIn("#(id)", tmux_conf)
            self.assertIn("clipboard-read = ask", ghostty_cfg)


if __name__ == "__main__":
    unittest.main()

"""Unit tests for theme_lib palette math, holiday rules, and generators."""

from __future__ import annotations

import datetime
from pathlib import Path
import sys
import unittest

REPO_ROOT = Path(__file__).resolve().parents[2]
LIBEXEC_DIR = REPO_ROOT / "libexec"
if str(LIBEXEC_DIR) not in sys.path:
    sys.path.insert(0, str(LIBEXEC_DIR))

from theme_lib.generators import (
    build_fzf_color_opts,
    generate_active_theme_file_text,
    generate_ghostty_theme_text,
    generate_tmux_theme_text,
)
from theme_lib.palette import (
    ALL_COLOR_KEYS,
    CORE_COLOR_KEYS,
    SOLARIZED_DARK_DEFAULTS,
    blend_hex,
    compute_easter_date,
    compute_thanksgiving_date,
    contrast_ratio,
    discover_builtin_themes,
    hex_to_rgb,
    relative_luminance,
    resolve_nearest_holiday_slug,
    rgb_semicolon,
)


class TestThemePalette(unittest.TestCase):
    def test_hex_and_luminance_math(self) -> None:
        self.assertEqual(hex_to_rgb("#002B36"), (0, 43, 54))
        self.assertEqual(rgb_semicolon("#2AA198"), "42;161;152")
        self.assertAlmostEqual(relative_luminance("#000000"), 0.0, places=5)
        self.assertAlmostEqual(relative_luminance("#FFFFFF"), 1.0, places=5)
        self.assertAlmostEqual(contrast_ratio("#000000", "#FFFFFF"), 21.0, places=2)
        self.assertEqual(blend_hex("#000000", "#FFFFFF", 0.0), "#FFFFFF")
        self.assertEqual(blend_hex("#000000", "#FFFFFF", 1.0), "#000000")

    def test_all_builtin_themes_complete_and_readable(self) -> None:
        themes = discover_builtin_themes(REPO_ROOT)
        self.assertGreaterEqual(len(themes), 20)
        self.assertIn("solarized-dark", themes)
        for slug, theme in themes.items():
            for key in ALL_COLOR_KEYS:
                self.assertIn(key, theme, f"{slug} missing {key}")
                self.assertRegex(theme[key], r"^#[0-9A-Fa-f]{6}$", f"{slug}.{key}")
            ratio = contrast_ratio(theme["BASE03"], theme["BASE0"])
            self.assertGreaterEqual(ratio, 4.0, f"{slug} BASE0/BASE03 contrast {ratio:.2f} too low")

    def test_holiday_calendar_dates(self) -> None:
        self.assertEqual(compute_easter_date(2026), datetime.date(2026, 4, 5))
        self.assertEqual(compute_thanksgiving_date(2026), datetime.date(2026, 11, 26))
        themes = discover_builtin_themes(REPO_ROOT)
        slug = resolve_nearest_holiday_slug(today=datetime.date(2026, 10, 31), themes=themes)
        self.assertEqual(slug, "halloween")


class TestThemeGenerators(unittest.TestCase):
    def test_generators_include_core_palette_values(self) -> None:
        themes = discover_builtin_themes(REPO_ROOT)
        sol = themes["solarized-dark"]
        fzf_opts = build_fzf_color_opts(sol)
        self.assertIn(f"bg:{sol['BASE03']}", fzf_opts)
        self.assertIn(f"fg:{sol['BASE0']}", fzf_opts)

        ghostty = generate_ghostty_theme_text(sol)
        self.assertIn(f"background = {sol['BASE03'].lower()}", ghostty)
        self.assertIn("palette = 0=", ghostty)

        tmux = generate_tmux_theme_text(sol)
        self.assertIn(sol["BASE02"], tmux)

        active = generate_active_theme_file_text(sol)
        for key in CORE_COLOR_KEYS:
            self.assertIn(f'{key}="{sol[key]}"', active)
        self.assertEqual(sol["BASE03"], SOLARIZED_DARK_DEFAULTS["BASE03"])


if __name__ == "__main__":
    unittest.main()

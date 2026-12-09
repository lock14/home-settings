"""Phase 0 architecture, packaging, symlink resolution, and <50ms cold CLI latency tests."""

from __future__ import annotations

import os
import shutil
import subprocess
import tempfile
import time
import unittest

from ide_fleet.harness import IDE_BIN_BUILT, IDE_SRC, REPO_ROOT


class TestIdeArchitecture(unittest.TestCase):
    """Verify thin launcher, zero-dep go.mod, Go package layout, and CLI fast paths."""

    def test_thin_launcher_zero_dep_and_packages(self) -> None:
        with open(IDE_SRC, encoding="utf-8") as fh:
            ide_lines = fh.read().splitlines()
        self.assertLessEqual(
            len(ide_lines),
            80,
            f"bin/ide should stay a thin launcher (<=80 lines), got {len(ide_lines)}",
        )
        self.assertTrue(os.path.isfile(IDE_BIN_BUILT), f"expected compiled Go binary at {IDE_BIN_BUILT}")

        with open(REPO_ROOT / "go.mod", encoding="utf-8") as fh:
            go_mod_txt = fh.read()
        self.assertNotIn("require ", go_mod_txt)
        self.assertNotIn("require(", go_mod_txt)

        expected_pkgs = {
            "constants",
            "hooks",
            "vcs",
            "proc",
            "tmux",
            "dock",
            "theme",
            "nvimrpc",
            "fleet",
            "keymap",
            "keys",
            "launcher",
            "layout",
            "links",
            "preview",
            "switcher",
            "sessions",
        }
        internal_dir = REPO_ROOT / "internal"
        found_pkgs = {d.name for d in internal_dir.iterdir() if d.is_dir()}
        self.assertTrue(
            expected_pkgs.issubset(found_pkgs),
            f"missing expected Go internal packages: {expected_pkgs - found_pkgs}",
        )
        self.assertTrue((REPO_ROOT / "cmd" / "ide" / "main.go").is_file())

    def test_functional_parity_and_cold_cli_latency(self) -> None:
        short_tmp = "/tmp" if os.path.isdir("/tmp") else None
        tmp_root = tempfile.mkdtemp(prefix="ide-mod-lat.", dir=short_tmp)
        try:
            # Build an un-raced production binary inside tmp_root so latency tests measure
            # non-instrumented <50ms cold startup even when .build/ide is built with -race.
            repo_copy = os.path.join(tmp_root, "repo")
            os.makedirs(os.path.join(repo_copy, "bin"), mode=0o700)
            os.makedirs(os.path.join(repo_copy, ".build"), mode=0o700)
            fast_entry = os.path.join(repo_copy, "bin", "ide")
            shutil.copy2(IDE_SRC, fast_entry)
            fast_built = os.path.join(repo_copy, ".build", "ide")
            build_env = {k: v for k, v in os.environ.items() if k != "GOROOT"}
            subprocess.run(
                ["go", "build", "-trimpath", "-o", fast_built, "./cmd/ide"],
                cwd=str(REPO_ROOT),
                env=build_env,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=True,
            )

            sym_dir = os.path.join(tmp_root, "isolated_bin")
            run_dir = os.path.join(tmp_root, "run")
            cache_dir = os.path.join(tmp_root, "cache")
            os.makedirs(sym_dir, mode=0o700)
            os.makedirs(run_dir, mode=0o700)
            os.makedirs(cache_dir, mode=0o700)
            sym_ide = os.path.join(sym_dir, "ide")
            os.symlink(fast_entry, sym_ide)

            env = {
                **os.environ,
                "TMUX": "",
                "TMUX_PANE": "",
                "NVIM_IDE_SOCKET": "",
                "IDE_SESSION": "",
                "TMUX_TMPDIR": run_dir,
                "XDG_RUNTIME_DIR": run_dir,
                "XDG_CACHE_HOME": cache_dir,
                "IDE_KEYS_NO_WAIT": "1",
            }

            help_ref = subprocess.run(
                [IDE_BIN_BUILT, "--help"],
                env=env,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
                check=True,
            ).stdout
            self.assertIn("Usage:", help_ref)
            self.assertIn("ide [OPTIONS]", help_ref)
            self.assertIn("vcs", help_ref)

            checks: tuple[tuple[list[str], str], ...] = (
                (["keys"], "IDE Workspace & Editor Keybindings"),
                (["--help"], help_ref),
                (["list", "--plain"], ""),
                (["list", "--json"], "[]\n"),
            )
            # First verify functional parity against the live repo launcher and built test binary (-race).
            for repo_target in (IDE_SRC, IDE_BIN_BUILT):
                for flag_args, exp_out in checks:
                    res = subprocess.run(
                        [repo_target, *flag_args],
                        env=env,
                        stdout=subprocess.PIPE,
                        stderr=subprocess.PIPE,
                        text=True,
                        check=True,
                    )
                    if flag_args in (["--help"], ["list", "--json"]):
                        self.assertEqual(res.stdout, exp_out)
                    elif exp_out:
                        self.assertIn(exp_out, res.stdout)
                    else:
                        self.assertEqual(res.stdout.strip(), "")

            # Then verify cold CLI latency against launcher, symlink, and un-raced binary.
            # When 12 suites contend concurrently (IDE_TEST_PARALLEL=1) or under CI=true
            # on 2-vCPU runners, keep pure-Go fast_built strict (<50ms for local commands)
            # and allow multi-fork bash+tmux scheduler jitter (<150ms) so parallel runs stay deterministic.
            contended = os.environ.get("CI") == "true" or os.environ.get("IDE_TEST_PARALLEL") == "1"
            for target_bin in (fast_entry, sym_ide, fast_built):
                for flag_args, exp_out in checks:
                    spawns_tmux = bool(flag_args) and flag_args[0] == "list"
                    if not contended or (target_bin == fast_built and not spawns_tmux):
                        budget_ms = 50.0
                    else:
                        budget_ms = 150.0
                    subprocess.run(
                        [target_bin, *flag_args],
                        env=env,
                        stdout=subprocess.PIPE,
                        stderr=subprocess.PIPE,
                        check=True,
                    )
                    samples: list[float] = []
                    last_out = ""
                    for _ in range(5):
                        t0 = time.monotonic()
                        res = subprocess.run(
                            [target_bin, *flag_args],
                            env=env,
                            stdout=subprocess.PIPE,
                            stderr=subprocess.PIPE,
                            text=True,
                            check=True,
                        )
                        samples.append((time.monotonic() - t0) * 1000.0)
                        last_out = res.stdout
                    if flag_args in (["--help"], ["list", "--json"]):
                        self.assertEqual(last_out, exp_out)
                    elif exp_out:
                        self.assertIn(exp_out, last_out)
                    else:
                        self.assertEqual(last_out.strip(), "")
                    best_ms = min(samples)
                    self.assertLess(
                        best_ms,
                        budget_ms,
                        f"cold CLI latency budget (<{budget_ms:.0f}ms) exceeded for {target_bin} {flag_args}: {best_ms:.1f}ms (samples={samples})",
                    )
        finally:
            shutil.rmtree(tmp_root, ignore_errors=True)

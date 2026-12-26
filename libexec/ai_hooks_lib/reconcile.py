"""Reconcilers for agy, claude, and codex lifecycle hooks and keybindings."""

from __future__ import annotations

from collections.abc import Iterator
import contextlib
from dataclasses import dataclass
import fcntl
import hashlib
import json
import os
import re
import sys
import tempfile

from ai_hooks_lib.toml_edit import (
    CODEX_CANONICAL_LINE,
    is_managed_codex_notify_span,
    scan_toml_top_level,
)

try:
    import tomllib  # type: ignore[import-not-found]
except ImportError:
    tomllib = None  # type: ignore[assignment]

AGY_JUMP_ACTION = "subagent.jump_to_waiting"
AGY_MANAGED_JUMP_KEYS = ["alt+g"]
CLAUDE_THINKING_ACTION = "chat:thinkingToggle"
CLAUDE_MANAGED_KEY = "alt+g"

AGY_IDE_BLOCK = {
    "SessionStart": [
        {
            "type": "command",
            "command": '(if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state idle >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi); printf \'{}\\n\'',
            "timeout": 5,
        }
    ],
    "PreInvocation": [
        {
            "type": "command",
            "command": '(if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state running >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi); printf \'{}\\n\'',
            "timeout": 5,
        }
    ],
    "PreToolUse": [
        {
            "matcher": "ask_question",
            "hooks": [
                {
                    "type": "command",
                    "command": '(if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state approval -m "Waiting for user answer" >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi); printf \'{"decision":"allow"}\\n\'',
                    "timeout": 5,
                }
            ],
        }
    ],
    "PostToolUse": [
        {
            "matcher": "ask_question",
            "hooks": [
                {
                    "type": "command",
                    "command": '(if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state running >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi); printf \'{}\\n\'',
                    "timeout": 5,
                }
            ],
        }
    ],
    "Stop": [
        {
            "type": "command",
            "command": '(if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state done >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi); printf \'{"decision":"stop"}\\n\'',
            "timeout": 5,
        }
    ],
}

CLAUDE_EVENT_COMMANDS = (
    ("SessionStart", 'if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state idle </dev/null >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi'),
    ("UserPromptSubmit", 'if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state running </dev/null >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi'),
    ("PreToolUse", 'if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state running </dev/null >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi'),
    ("Notification", 'if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state approval >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi'),
    ("Stop", 'if [ -n "${TMUX:-}" ] && command -v ide >/dev/null 2>&1; then ide state done >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi'),
)

IDE_HOOK_CMD_RE = re.compile(r"(?:^|[\s;&|(])(?:~/.local/bin/|/[^\s\"']+/)?ide\s+(?:--agent-state|state)\b")


@dataclass(frozen=True)
class ReconcileConfig:
    """Configuration controlling target home directory, mode, and dry-run."""

    home_dir: str
    mode: str = "install"
    dry_run: bool = False

    @property
    def agy_hooks_path(self) -> str:
        return os.path.join(self.home_dir, ".gemini", "config", "hooks.json")

    @property
    def agy_keybindings_path(self) -> str:
        return os.path.join(self.home_dir, ".gemini", "antigravity-cli", "keybindings.json")

    @property
    def claude_settings_path(self) -> str:
        return os.path.join(self.home_dir, ".claude", "settings.json")

    @property
    def claude_keybindings_path(self) -> str:
        return os.path.join(self.home_dir, ".claude", "keybindings.json")

    @property
    def codex_config_path(self) -> str:
        return os.path.join(self.home_dir, ".codex", "config.toml")


@contextlib.contextmanager
def locked_target(cfg: ReconcileConfig, path: str) -> Iterator[None]:
    """Acquire an exclusive flock for path inside an XDG 0700 lock directory."""
    if cfg.dry_run:
        yield
        return
    cache_home = os.environ.get("XDG_CACHE_HOME", "").strip() or os.path.join(cfg.home_dir, ".cache")
    lock_dir = os.path.join(cache_home, "home-settings", "locks")
    os.makedirs(lock_dir, mode=0o700, exist_ok=True)
    digest = hashlib.sha256(os.path.realpath(path).encode("utf-8")).hexdigest()[:16]
    lock_path = os.path.join(lock_dir, f"hs-ai-hook-{digest}.lock")
    flags = os.O_CREAT | os.O_RDWR | getattr(os, "O_NOFOLLOW", 0)
    fd = os.open(lock_path, flags, 0o600)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX)
        yield
    finally:
        try:
            fcntl.flock(fd, fcntl.LOCK_UN)
        finally:
            os.close(fd)


def _write_sibling_atomic(path: str, content: str) -> None:
    parent = os.path.dirname(path)
    os.makedirs(parent, mode=0o700, exist_ok=True)
    fd, tmp_path = tempfile.mkstemp(prefix=".hs-hooks-", dir=parent)
    try:
        os.fchmod(fd, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(content)
        os.replace(tmp_path, path)
    except Exception:
        try:
            os.unlink(tmp_path)
        except OSError:
            pass
        raise


def atomic_write_text(cfg: ReconcileConfig, path: str, content: str) -> None:
    """Atomically write content to path with a single pre-mutation backup."""
    if cfg.dry_run:
        print(f"  [DryRun] write {path}")
        return
    if os.path.isfile(path):
        try:
            with open(path, "r", encoding="utf-8") as fh:
                existing = fh.read()
        except OSError:
            existing = None
        if existing == content:
            return
        bak_path = path + ".bak"
        if existing is not None and not os.path.exists(bak_path) and not os.path.islink(bak_path):
            _write_sibling_atomic(bak_path, existing)
    _write_sibling_atomic(path, content)


def remove_file_and_prune_empty(cfg: ReconcileConfig, path: str, stop_dir: str) -> None:
    """Remove path and prune empty parent directories up to stop_dir."""
    if cfg.dry_run:
        if os.path.exists(path):
            print(f"  [DryRun] rm -f {path}")
        return
    try:
        os.unlink(path)
    except FileNotFoundError:
        return
    cur = os.path.dirname(path)
    stop_real = os.path.realpath(stop_dir)
    while cur and os.path.realpath(cur) != stop_real:
        try:
            os.rmdir(cur)
        except OSError:
            break
        cur = os.path.dirname(cur)


def load_json_dict(path: str) -> dict[str, object] | None:
    """Load a JSON object from path, returning None on invalid or non-dict input."""
    if not os.path.isfile(path):
        return {}
    try:
        with open(path, "r", encoding="utf-8") as fh:
            raw = fh.read().strip()
        if not raw:
            return {}
        data = json.loads(raw)
        return data if isinstance(data, dict) else None
    except (OSError, ValueError):
        return None


def reconcile_agy(cfg: ReconcileConfig) -> None:
    """Install or remove the managed agy ide-state hook block."""
    path = cfg.agy_hooks_path
    with locked_target(cfg, path):
        data = load_json_dict(path)
        if data is None:
            print(f"  Skipping {path} (existing file is not a JSON object).")
            return
        if cfg.mode == "uninstall":
            if "ide-state" not in data:
                return
            updated = {k: v for k, v in data.items() if k != "ide-state"}
            if not updated:
                remove_file_and_prune_empty(cfg, path, cfg.home_dir)
            else:
                atomic_write_text(cfg, path, json.dumps(updated, indent=2) + "\n")
            return

        if data.get("ide-state") == AGY_IDE_BLOCK and os.path.isfile(path):
            return
        updated = dict(data)
        updated["ide-state"] = AGY_IDE_BLOCK
        atomic_write_text(cfg, path, json.dumps(updated, indent=2) + "\n")


def _strip_claude_ide_entries(groups: object) -> list[dict[str, object]]:
    if not isinstance(groups, list):
        return []
    kept_groups: list[dict[str, object]] = []
    for grp in groups:
        if not isinstance(grp, dict):
            continue
        hooks_list = grp.get("hooks")
        if not isinstance(hooks_list, list):
            kept_groups.append(grp)
            continue
        rem_hooks = [
            h
            for h in hooks_list
            if not (
                isinstance(h, dict)
                and isinstance(h.get("command"), str)
                and IDE_HOOK_CMD_RE.search(str(h["command"]))
            )
        ]
        if rem_hooks:
            new_grp = dict(grp)
            new_grp["hooks"] = rem_hooks
            kept_groups.append(new_grp)
    return kept_groups


def reconcile_claude(cfg: ReconcileConfig) -> None:
    """Install or remove managed Claude lifecycle hooks while preserving user hooks."""
    path = cfg.claude_settings_path
    with locked_target(cfg, path):
        data = load_json_dict(path)
        if data is None:
            print(f"  Skipping {path} (existing file is not a JSON object).")
            return
        if cfg.mode == "uninstall":
            if not os.path.isfile(path):
                return
            raw_hooks = data.get("hooks")
            if not isinstance(raw_hooks, dict):
                return
            changed = False
            new_hooks: dict[str, object] = {}
            for ev_name, ev_groups in raw_hooks.items():
                cleaned = _strip_claude_ide_entries(ev_groups)
                if cleaned != ev_groups:
                    changed = True
                if cleaned:
                    new_hooks[ev_name] = cleaned
            if not changed:
                return
            updated = dict(data)
            if new_hooks:
                updated["hooks"] = new_hooks
            else:
                updated.pop("hooks", None)
            if not updated:
                remove_file_and_prune_empty(cfg, path, cfg.home_dir)
            else:
                atomic_write_text(cfg, path, json.dumps(updated, indent=2) + "\n")
            return

        updated = dict(data)
        raw_hooks = updated.get("hooks")
        hooks_map: dict[str, object] = dict(raw_hooks) if isinstance(raw_hooks, dict) else {}
        for ev_name, cmd_str in CLAUDE_EVENT_COMMANDS:
            cleaned_groups = _strip_claude_ide_entries(hooks_map.get(ev_name))
            cleaned_groups.append({"hooks": [{"type": "command", "command": cmd_str}]})
            hooks_map[ev_name] = cleaned_groups
        updated["hooks"] = hooks_map
        rendered = json.dumps(updated, indent=2) + "\n"
        if os.path.isfile(path):
            try:
                with open(path, "r", encoding="utf-8") as fh:
                    if fh.read() == rendered:
                        return
            except OSError:
                pass
        atomic_write_text(cfg, path, rendered)


def reconcile_codex(cfg: ReconcileConfig) -> None:
    """Install or remove the managed codex top-level notify hook."""
    path = cfg.codex_config_path
    with locked_target(cfg, path):
        existing = ""
        if os.path.isfile(path):
            try:
                with open(path, "r", encoding="utf-8") as fh:
                    existing = fh.read()
            except OSError:
                return

        parsed_doc: dict[str, object] | None = None
        if tomllib is not None and existing.strip():
            try:
                loaded = tomllib.loads(existing)
                if isinstance(loaded, dict):
                    parsed_doc = loaded
            except Exception:
                print(f"  Skipping {path} (existing file is not valid TOML).")
                return

        lines = existing.splitlines()
        first_table_idx, top_stmts = scan_toml_top_level(lines)
        notify_spans = [(s, e) for (s, e, k) in top_stmts if k == "notify"]

        if cfg.mode == "uninstall":
            if not os.path.isfile(path) or not notify_spans:
                return
            remove_lines: set[int] = set()
            for s, e in notify_spans:
                if is_managed_codex_notify_span(lines, s, e, parsed_doc):
                    for li in range(s, e + 1):
                        remove_lines.add(li)
            if not remove_lines:
                return
            kept = [ln for idx, ln in enumerate(lines) if idx not in remove_lines]
            while kept and not kept[0].strip():
                kept.pop(0)
            body = ("\n".join(kept).rstrip() + "\n") if any(k.strip() for k in kept) else ""
            if not body:
                remove_file_and_prune_empty(cfg, path, cfg.home_dir)
            else:
                atomic_write_text(cfg, path, body)
            return

        managed_spans = [
            (s, e) for (s, e) in notify_spans if is_managed_codex_notify_span(lines, s, e, parsed_doc)
        ]
        saw_custom_notify = len(notify_spans) > len(managed_spans)
        new_lines = list(lines)

        if managed_spans:
            for idx_span, (s, e) in enumerate(reversed(managed_spans)):
                if idx_span == len(managed_spans) - 1:
                    new_lines[s : e + 1] = [CODEX_CANONICAL_LINE]
                else:
                    del new_lines[s : e + 1]
        elif not saw_custom_notify:
            if first_table_idx is None:
                if new_lines and not new_lines[-1].strip():
                    new_lines.insert(len(new_lines) - 1, CODEX_CANONICAL_LINE)
                else:
                    new_lines.append(CODEX_CANONICAL_LINE)
            else:
                if first_table_idx == 0 or new_lines[first_table_idx - 1].strip():
                    insert_block = [CODEX_CANONICAL_LINE, ""]
                else:
                    insert_block = [CODEX_CANONICAL_LINE]
                new_lines[first_table_idx:first_table_idx] = insert_block

        rendered = "\n".join(new_lines).rstrip() + "\n"
        if os.path.isfile(path) and existing == rendered:
            return
        atomic_write_text(cfg, path, rendered)


def reconcile_agy_keybindings(cfg: ReconcileConfig) -> None:
    """Install or remove the managed agy alt+g waiting-subagent binding."""
    path = cfg.agy_keybindings_path
    with locked_target(cfg, path):
        data = load_json_dict(path)
        if data is None:
            print(f"  Skipping {path} (existing file is not a JSON object).")
            return
        if cfg.mode == "uninstall":
            if not os.path.isfile(path):
                return
            if data.get(AGY_JUMP_ACTION) != AGY_MANAGED_JUMP_KEYS:
                return
            updated = {k: v for k, v in data.items() if k != AGY_JUMP_ACTION}
            if not updated:
                remove_file_and_prune_empty(cfg, path, cfg.home_dir)
            else:
                atomic_write_text(cfg, path, json.dumps(updated, indent=2) + "\n")
            return

        if AGY_JUMP_ACTION in data:
            return
        updated = dict(data)
        updated[AGY_JUMP_ACTION] = list(AGY_MANAGED_JUMP_KEYS)
        atomic_write_text(cfg, path, json.dumps(updated, indent=2) + "\n")


def reconcile_claude_keybindings(cfg: ReconcileConfig) -> None:
    """Install or remove the managed Claude alt+g thinking-toggle binding."""
    path = cfg.claude_keybindings_path
    with locked_target(cfg, path):
        data = load_json_dict(path)
        if data is None:
            print(f"  Skipping {path} (existing file is not a JSON object).")
            return
        raw_blocks = data.get("bindings")
        if raw_blocks is not None and not isinstance(raw_blocks, list):
            print(f"  Skipping {path} ('bindings' is not a list).")
            return

        if cfg.mode == "uninstall":
            if not os.path.isfile(path) or not isinstance(raw_blocks, list):
                return
            changed = False
            kept_blocks: list[object] = []
            for blk in raw_blocks:
                if not isinstance(blk, dict) or blk.get("context") != "Chat" or not isinstance(blk.get("bindings"), dict):
                    kept_blocks.append(blk)
                    continue
                bmap = dict(blk["bindings"])
                had_managed_g = bmap.get(CLAUDE_MANAGED_KEY) == CLAUDE_THINKING_ACTION
                if had_managed_g:
                    bmap.pop(CLAUDE_MANAGED_KEY, None)
                    changed = True
                if "meta+t" in bmap and bmap["meta+t"] is None and had_managed_g:
                    bmap.pop("meta+t", None)
                    changed = True
                if bmap or set(blk.keys()) - {"context", "bindings"}:
                    new_blk = dict(blk)
                    new_blk["bindings"] = bmap
                    kept_blocks.append(new_blk)
                else:
                    changed = True
            if not changed:
                return
            updated = dict(data)
            if kept_blocks:
                updated["bindings"] = kept_blocks
            else:
                updated.pop("bindings", None)
            if not updated or set(updated.keys()) <= {"$schema", "$docs"}:
                remove_file_and_prune_empty(cfg, path, cfg.home_dir)
            else:
                atomic_write_text(cfg, path, json.dumps(updated, indent=2) + "\n")
            return

        blocks: list[object] = list(raw_blocks) if isinstance(raw_blocks, list) else []
        chat_idx: int | None = None
        for idx, blk in enumerate(blocks):
            if not isinstance(blk, dict) or blk.get("context") != "Chat":
                continue
            bmap = blk.get("bindings")
            if not isinstance(bmap, dict):
                return
            if chat_idx is None:
                chat_idx = idx
            if ("meta+t" in bmap and bmap["meta+t"] is not None) or "alt+t" in bmap:
                return
            if CLAUDE_MANAGED_KEY in bmap and bmap[CLAUDE_MANAGED_KEY] != CLAUDE_THINKING_ACTION:
                return
            for k_chord, v_act in bmap.items():
                if v_act == CLAUDE_THINKING_ACTION and k_chord != CLAUDE_MANAGED_KEY:
                    return

        if chat_idx is None:
            blocks.append({"context": "Chat", "bindings": {"meta+t": None, CLAUDE_MANAGED_KEY: CLAUDE_THINKING_ACTION}})
        else:
            raw_blk = blocks[chat_idx]
            if not isinstance(raw_blk, dict) or not isinstance(raw_blk.get("bindings"), dict):
                return
            target_blk: dict[str, object] = dict(raw_blk)
            target_bmap: dict[str, object] = dict(raw_blk["bindings"])
            target_bmap["meta+t"] = None
            target_bmap[CLAUDE_MANAGED_KEY] = CLAUDE_THINKING_ACTION
            target_blk["bindings"] = target_bmap
            blocks[chat_idx] = target_blk

        updated = dict(data)
        updated["bindings"] = blocks
        rendered = json.dumps(updated, indent=2) + "\n"
        if os.path.isfile(path):
            try:
                with open(path, "r", encoding="utf-8") as fh:
                    if fh.read() == rendered:
                        return
            except OSError:
                pass
        atomic_write_text(cfg, path, rendered)


def reconcile_all(cfg: ReconcileConfig) -> None:
    """Run all managed AI CLI hook and keybinding reconcilers."""
    reconcile_agy(cfg)
    reconcile_claude(cfg)
    reconcile_codex(cfg)
    reconcile_agy_keybindings(cfg)
    reconcile_claude_keybindings(cfg)


def main(argv: list[str] | None = None) -> int:
    """CLI entrypoint expecting [home_dir, mode, dry_run]."""
    args = sys.argv[1:] if argv is None else argv
    if len(args) < 3:
        sys.stderr.write("Usage: ai_hooks_lib <HOME> <install|uninstall> <true|false>\n")
        return 1
    cfg = ReconcileConfig(
        home_dir=args[0],
        mode=args[1],
        dry_run=args[2].lower() == "true",
    )
    reconcile_all(cfg)
    return 0

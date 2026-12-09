#!/bin/bash
# Stage 75: Idempotent AI CLI lifecycle hooks (agy, claude, and codex) for ide state reporting.

set -euo pipefail

MODULE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SETUP_DIR="$(cd "$MODULE_DIR/.." && pwd)"

# shellcheck source=/dev/null
. "$SETUP_DIR/lib/log.sh"
# shellcheck source=/dev/null
. "$SETUP_DIR/lib/os.sh"

DRY_RUN="${DRY_RUN:-false}"
MODE="install"
if [ "${1:-}" = "--uninstall" ]; then
    MODE="uninstall"
fi

PY_BIN="/usr/bin/python3"
if [ ! -x "$PY_BIN" ]; then
    if command -v python3 >/dev/null 2>&1; then
        PY_BIN="python3"
    else
        echo "  Skipping AI CLI lifecycle hooks (python3 not found)."
        exit 0
    fi
fi

if [ "$MODE" = "uninstall" ]; then
    echo "  Removing managed AI CLI lifecycle hooks..."
else
    echo "  Configuring AI CLI lifecycle hooks (agy, claude, codex)..."
fi

"$PY_BIN" -B - "$HOME" "$MODE" "$DRY_RUN" <<'PY'
from __future__ import annotations

import contextlib
import fcntl
import hashlib
import json
import os
import re
import sys
import tempfile
from collections.abc import Iterator

try:
    import tomllib  # type: ignore[import-not-found]
except ImportError:
    tomllib = None  # type: ignore[assignment]

sys.dont_write_bytecode = True

home_dir = sys.argv[1]
mode = sys.argv[2]
dry_run = sys.argv[3].lower() == "true"

AGY_HOOKS_PATH = os.path.join(home_dir, ".gemini", "config", "hooks.json")
AGY_KEYBINDINGS_PATH = os.path.join(home_dir, ".gemini", "antigravity-cli", "keybindings.json")
CLAUDE_SETTINGS_PATH = os.path.join(home_dir, ".claude", "settings.json")
CLAUDE_KEYBINDINGS_PATH = os.path.join(home_dir, ".claude", "keybindings.json")
CODEX_CONFIG_PATH = os.path.join(home_dir, ".codex", "config.toml")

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
CODEX_IDE_NOTIFY_RE = re.compile(
    r'^\s*(?:"notify"|\'notify\'|notify)\s*=\s*\[\s*"[^"]*ide"\s*,\s*"(?:--agent-state|state)"\s*,\s*"done"\s*,?\s*\]\s*$'
)
CODEX_CANONICAL_LINE = 'notify = ["ide", "state", "done"]'


@contextlib.contextmanager
def locked_target(path: str) -> Iterator[None]:
    if dry_run:
        yield
        return
    digest = hashlib.sha256(os.path.realpath(path).encode("utf-8")).hexdigest()[:16]
    lock_path = os.path.join(tempfile.gettempdir(), f"hs-ai-hook-{digest}.lock")
    fd = os.open(lock_path, os.O_CREAT | os.O_RDWR, 0o600)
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


def atomic_write_text(path: str, content: str) -> None:
    if dry_run:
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


def remove_file_and_prune_empty(path: str, stop_dir: str) -> None:
    if dry_run:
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


def reconcile_agy() -> None:
    with locked_target(AGY_HOOKS_PATH):
        data = load_json_dict(AGY_HOOKS_PATH)
        if data is None:
            print(f"  Skipping {AGY_HOOKS_PATH} (existing file is not a JSON object).")
            return
        if mode == "uninstall":
            if "ide-state" not in data:
                return
            updated = {k: v for k, v in data.items() if k != "ide-state"}
            if not updated:
                remove_file_and_prune_empty(AGY_HOOKS_PATH, home_dir)
            else:
                atomic_write_text(AGY_HOOKS_PATH, json.dumps(updated, indent=2) + "\n")
            return

        if data.get("ide-state") == AGY_IDE_BLOCK and os.path.isfile(AGY_HOOKS_PATH):
            return
        updated = dict(data)
        updated["ide-state"] = AGY_IDE_BLOCK
        atomic_write_text(AGY_HOOKS_PATH, json.dumps(updated, indent=2) + "\n")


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


def reconcile_claude() -> None:
    with locked_target(CLAUDE_SETTINGS_PATH):
        data = load_json_dict(CLAUDE_SETTINGS_PATH)
        if data is None:
            print(f"  Skipping {CLAUDE_SETTINGS_PATH} (existing file is not a JSON object).")
            return
        if mode == "uninstall":
            if not os.path.isfile(CLAUDE_SETTINGS_PATH):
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
                remove_file_and_prune_empty(CLAUDE_SETTINGS_PATH, home_dir)
            else:
                atomic_write_text(CLAUDE_SETTINGS_PATH, json.dumps(updated, indent=2) + "\n")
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
        if os.path.isfile(CLAUDE_SETTINGS_PATH):
            try:
                with open(CLAUDE_SETTINGS_PATH, "r", encoding="utf-8") as fh:
                    if fh.read() == rendered:
                        return
            except OSError:
                pass
        atomic_write_text(CLAUDE_SETTINGS_PATH, rendered)


def _strip_toml_comment_from_line(line: str, in_ml: str | None) -> tuple[str, str | None]:
    """Return line with trailing outside-string TOML comment stripped, plus updated multiline delimiter."""
    out: list[str] = []
    i = 0
    n = len(line)
    while i < n:
        if in_ml == '"""':
            if line[i] == "\\" and i + 1 < n:
                out.append(line[i : i + 2])
                i += 2
                continue
            if line.startswith('"""', i):
                q_end = i + 3
                while q_end < n and line[q_end] == '"' and q_end - i < 5:
                    q_end += 1
                out.append(line[i:q_end])
                in_ml = None
                i = q_end
                continue
            out.append(line[i])
            i += 1
        elif in_ml == "'''":
            if line.startswith("'''", i):
                q_end = i + 3
                while q_end < n and line[q_end] == "'" and q_end - i < 5:
                    q_end += 1
                out.append(line[i:q_end])
                in_ml = None
                i = q_end
                continue
            out.append(line[i])
            i += 1
        else:
            ch = line[i]
            if ch == "#":
                break
            if line.startswith('"""', i):
                in_ml = '"""'
                out.append('"""')
                i += 3
            elif line.startswith("'''", i):
                in_ml = "'''"
                out.append("'''")
                i += 3
            elif ch == '"':
                out.append(ch)
                i += 1
                while i < n:
                    out.append(line[i])
                    if line[i] == "\\" and i + 1 < n:
                        out.append(line[i + 1])
                        i += 2
                    elif line[i] == '"':
                        i += 1
                        break
                    else:
                        i += 1
            elif ch == "'":
                out.append(ch)
                i += 1
                while i < n:
                    out.append(line[i])
                    if line[i] == "'":
                        i += 1
                        break
                    i += 1
            else:
                out.append(ch)
                i += 1
    return "".join(out), in_ml


def _extract_toml_lhs_key(stmt_text: str) -> str | None:
    m = re.match(r"""^\s*(?:"([^"\\]*)"|'([^']*)'|([A-Za-z0-9_-]+))\s*=""", stmt_text)
    if not m:
        return None
    return m.group(1) or m.group(2) or m.group(3)


def _scan_toml_top_level(lines: list[str]) -> tuple[int | None, list[tuple[int, int, str]]]:
    """Locate the first real [table] header line and all top-level key=value spans."""
    in_ml: str | None = None
    bracket_depth = 0
    brace_depth = 0
    stmt_start: int | None = None
    first_table_line: int | None = None
    top_stmts: list[tuple[int, int, str]] = []

    for idx, ln in enumerate(lines):
        if in_ml is None and bracket_depth == 0 and brace_depth == 0 and stmt_start is None:
            stripped = ln.lstrip(" \t")
            if not stripped or stripped.startswith("#"):
                continue
            if stripped.startswith("["):
                first_table_line = idx
                break
            stmt_start = idx

        i = 0
        n = len(ln)
        while i < n:
            if in_ml == '"""':
                if ln[i] == "\\" and i + 1 < n:
                    i += 2
                    continue
                if ln.startswith('"""', i):
                    q_end = i + 3
                    while q_end < n and ln[q_end] == '"' and q_end - i < 5:
                        q_end += 1
                    in_ml = None
                    i = q_end
                    continue
                i += 1
            elif in_ml == "'''":
                if ln.startswith("'''", i):
                    q_end = i + 3
                    while q_end < n and ln[q_end] == "'" and q_end - i < 5:
                        q_end += 1
                    in_ml = None
                    i = q_end
                    continue
                i += 1
            else:
                ch = ln[i]
                if ch == "#":
                    break
                if ln.startswith('"""', i):
                    in_ml = '"""'
                    i += 3
                elif ln.startswith("'''", i):
                    in_ml = "'''"
                    i += 3
                elif ch == '"':
                    i += 1
                    while i < n:
                        if ln[i] == "\\" and i + 1 < n:
                            i += 2
                        elif ln[i] == '"':
                            i += 1
                            break
                        else:
                            i += 1
                elif ch == "'":
                    i += 1
                    while i < n:
                        if ln[i] == "'":
                            i += 1
                            break
                        i += 1
                elif ch == "[":
                    bracket_depth += 1
                    i += 1
                elif ch == "]":
                    if bracket_depth > 0:
                        bracket_depth -= 1
                    i += 1
                elif ch == "{":
                    brace_depth += 1
                    i += 1
                elif ch == "}":
                    if brace_depth > 0:
                        brace_depth -= 1
                    i += 1
                else:
                    i += 1

        if stmt_start is not None and in_ml is None and bracket_depth == 0 and brace_depth == 0:
            stmt_chunks: list[str] = []
            ml_tmp: str | None = None
            for s_i in range(stmt_start, idx + 1):
                clean_s, ml_tmp = _strip_toml_comment_from_line(lines[s_i], ml_tmp)
                stmt_chunks.append(clean_s)
            key = _extract_toml_lhs_key(" ".join(stmt_chunks))
            if key is not None:
                top_stmts.append((stmt_start, idx, key))
            stmt_start = None

    return first_table_line, top_stmts


def _is_managed_codex_notify_span(lines: list[str], start: int, end: int, parsed_doc: dict[str, object] | None) -> bool:
    if parsed_doc is not None and "notify" in parsed_doc:
        val = parsed_doc.get("notify")
        if isinstance(val, list) and len(val) == 3 and all(isinstance(x, str) for x in val):
            cmd_name = os.path.basename(str(val[0]))
            if cmd_name == "ide" and val[1] in ("--agent-state", "state") and val[2] == "done":
                return True
        return False
    chunks: list[str] = []
    ml_tmp: str | None = None
    for s_i in range(start, end + 1):
        clean_s, ml_tmp = _strip_toml_comment_from_line(lines[s_i], ml_tmp)
        chunks.append(clean_s)
    joined = " ".join(chunks)
    return bool(CODEX_IDE_NOTIFY_RE.match(joined))


def reconcile_codex() -> None:
    with locked_target(CODEX_CONFIG_PATH):
        existing = ""
        if os.path.isfile(CODEX_CONFIG_PATH):
            try:
                with open(CODEX_CONFIG_PATH, "r", encoding="utf-8") as fh:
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
                print(f"  Skipping {CODEX_CONFIG_PATH} (existing file is not valid TOML).")
                return

        lines = existing.splitlines()
        first_table_idx, top_stmts = _scan_toml_top_level(lines)
        notify_spans = [(s, e) for (s, e, k) in top_stmts if k == "notify"]

        if mode == "uninstall":
            if not os.path.isfile(CODEX_CONFIG_PATH) or not notify_spans:
                return
            remove_lines: set[int] = set()
            for s, e in notify_spans:
                if _is_managed_codex_notify_span(lines, s, e, parsed_doc):
                    for li in range(s, e + 1):
                        remove_lines.add(li)
            if not remove_lines:
                return
            kept = [ln for idx, ln in enumerate(lines) if idx not in remove_lines]
            while kept and not kept[0].strip():
                kept.pop(0)
            body = ("\n".join(kept).rstrip() + "\n") if any(k.strip() for k in kept) else ""
            if not body:
                remove_file_and_prune_empty(CODEX_CONFIG_PATH, home_dir)
            else:
                atomic_write_text(CODEX_CONFIG_PATH, body)
            return

        managed_spans = [(s, e) for (s, e) in notify_spans if _is_managed_codex_notify_span(lines, s, e, parsed_doc)]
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
        if os.path.isfile(CODEX_CONFIG_PATH) and existing == rendered:
            return
        atomic_write_text(CODEX_CONFIG_PATH, rendered)


reconcile_agy()
reconcile_claude()
reconcile_codex()


def reconcile_agy_keybindings() -> None:
    with locked_target(AGY_KEYBINDINGS_PATH):
        data = load_json_dict(AGY_KEYBINDINGS_PATH)
        if data is None:
            print(f"  Skipping {AGY_KEYBINDINGS_PATH} (existing file is not a JSON object).")
            return
        if mode == "uninstall":
            if not os.path.isfile(AGY_KEYBINDINGS_PATH):
                return
            if data.get(AGY_JUMP_ACTION) != AGY_MANAGED_JUMP_KEYS:
                return
            updated = {k: v for k, v in data.items() if k != AGY_JUMP_ACTION}
            if not updated:
                remove_file_and_prune_empty(AGY_KEYBINDINGS_PATH, home_dir)
            else:
                atomic_write_text(AGY_KEYBINDINGS_PATH, json.dumps(updated, indent=2) + "\n")
            return

        if AGY_JUMP_ACTION in data:
            return
        updated = dict(data)
        updated[AGY_JUMP_ACTION] = list(AGY_MANAGED_JUMP_KEYS)
        atomic_write_text(AGY_KEYBINDINGS_PATH, json.dumps(updated, indent=2) + "\n")


def reconcile_claude_keybindings() -> None:
    with locked_target(CLAUDE_KEYBINDINGS_PATH):
        data = load_json_dict(CLAUDE_KEYBINDINGS_PATH)
        if data is None:
            print(f"  Skipping {CLAUDE_KEYBINDINGS_PATH} (existing file is not a JSON object).")
            return
        raw_blocks = data.get("bindings")
        if raw_blocks is not None and not isinstance(raw_blocks, list):
            print(f"  Skipping {CLAUDE_KEYBINDINGS_PATH} ('bindings' is not a list).")
            return

        if mode == "uninstall":
            if not os.path.isfile(CLAUDE_KEYBINDINGS_PATH) or not isinstance(raw_blocks, list):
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
                remove_file_and_prune_empty(CLAUDE_KEYBINDINGS_PATH, home_dir)
            else:
                atomic_write_text(CLAUDE_KEYBINDINGS_PATH, json.dumps(updated, indent=2) + "\n")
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
            target_blk = dict(blocks[chat_idx])  # type: ignore[arg-type]
            target_bmap = dict(target_blk["bindings"])  # type: ignore[arg-type]
            target_bmap["meta+t"] = None
            target_bmap[CLAUDE_MANAGED_KEY] = CLAUDE_THINKING_ACTION
            target_blk["bindings"] = target_bmap
            blocks[chat_idx] = target_blk

        updated = dict(data)
        updated["bindings"] = blocks
        rendered = json.dumps(updated, indent=2) + "\n"
        if os.path.isfile(CLAUDE_KEYBINDINGS_PATH):
            try:
                with open(CLAUDE_KEYBINDINGS_PATH, "r", encoding="utf-8") as fh:
                    if fh.read() == rendered:
                        return
            except OSError:
                pass
        atomic_write_text(CLAUDE_KEYBINDINGS_PATH, rendered)


reconcile_agy_keybindings()
reconcile_claude_keybindings()
PY

"""Minimal TOML lexical helpers for editing top-level codex notify entries."""

from __future__ import annotations

import os
import re

CODEX_IDE_NOTIFY_RE = re.compile(
    r'^\s*(?:"notify"|\'notify\'|notify)\s*=\s*\[\s*"[^"]*ide"\s*,\s*"(?:--agent-state|state)"\s*,\s*"done"\s*,?\s*\]\s*$'
)
CODEX_CANONICAL_LINE = 'notify = ["ide", "state", "done"]'


def strip_toml_comment_from_line(line: str, in_ml: str | None) -> tuple[str, str | None]:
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


def extract_toml_lhs_key(stmt_text: str) -> str | None:
    """Return the left-hand key name from a top-level TOML assignment."""
    m = re.match(r"""^\s*(?:"([^"\\]*)"|'([^']*)'|([A-Za-z0-9_-]+))\s*=""", stmt_text)
    if not m:
        return None
    return m.group(1) or m.group(2) or m.group(3)


def scan_toml_top_level(lines: list[str]) -> tuple[int | None, list[tuple[int, int, str]]]:
    """Locate the first real table header line and all top-level key assignments."""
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
                clean_s, ml_tmp = strip_toml_comment_from_line(lines[s_i], ml_tmp)
                stmt_chunks.append(clean_s)
            key = extract_toml_lhs_key(" ".join(stmt_chunks))
            if key is not None:
                top_stmts.append((stmt_start, idx, key))
            stmt_start = None

    return first_table_line, top_stmts


def is_managed_codex_notify_span(
    lines: list[str],
    start: int,
    end: int,
    parsed_doc: dict[str, object] | None,
) -> bool:
    """Return True when the given notify assignment span is managed by home-settings."""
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
        clean_s, ml_tmp = strip_toml_comment_from_line(lines[s_i], ml_tmp)
        chunks.append(clean_s)
    joined = " ".join(chunks)
    return bool(CODEX_IDE_NOTIFY_RE.match(joined))

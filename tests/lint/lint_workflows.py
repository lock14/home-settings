"""Validate GitHub Actions workflow pinning, timeouts, gates, and Go version parity."""

from __future__ import annotations

from pathlib import Path
import re
import sys

if not getattr(sys, "pycache_prefix", None):
    sys.dont_write_bytecode = True

_USES_RE = re.compile(r"^\s*(?:-\s*)?uses:\s+([A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+)@([^\s#]+)", re.MULTILINE)
_SHA_RE = re.compile(r"^[0-9a-f]{40}$")
_JOB_HDR_RE = re.compile(r"^  ([a-z][a-z0-9_-]*):\s*$", re.MULTILINE)
_TIMEOUT_RE = re.compile(r"^    timeout-minutes:\s*\d+\s*$", re.MULTILINE)
_GO_MOD_RE = re.compile(r"^go\s+([0-9]+(?:\.[0-9]+)+)\s*$", re.MULTILINE)
_GO_VER_RE = re.compile(r"""^\s*go-version(?:-input)?:\s*['"]?([0-9]+(?:\.[0-9]+)+)['"]?\s*$""", re.MULTILINE)
_MISE_GO_RE = re.compile(r"""\[\[tools\.go\]\]\s*\n\s*version\s*=\s*['"]([0-9]+(?:\.[0-9]+)+)['"]""")


def _split_jobs(text: str) -> dict[str, str]:
    m = re.search(r"^jobs:\s*\n", text, re.MULTILINE)
    if not m:
        return {}
    body = text[m.end() :]
    matches = list(_JOB_HDR_RE.finditer(body))
    jobs: dict[str, str] = {}
    for idx, jm in enumerate(matches):
        start = jm.start()
        end = matches[idx + 1].start() if idx + 1 < len(matches) else len(body)
        jobs[jm.group(1)] = body[start:end]
    return jobs


def lint_workflows(root_dir: str) -> list[str]:
    """Return governance violations across workflows, mise.lock, and go.mod."""
    root = Path(root_dir)
    wf_dir = root / ".github" / "workflows"
    ci_path = wf_dir / "ci.yml"
    sec_path = wf_dir / "security.yml"
    macos_path = wf_dir / "macos.yml"
    errors: list[str] = []

    if not ci_path.is_file():
        errors.append(f"{ci_path}: missing required CI workflow")
        return errors
    if not sec_path.is_file():
        errors.append(f"{sec_path}: missing required Security workflow")
        return errors
    if not macos_path.is_file():
        errors.append(f"{macos_path}: missing required macOS CI workflow")
        return errors

    ci_text = ci_path.read_text(encoding="utf-8")
    sec_text = sec_path.read_text(encoding="utf-8")
    macos_text = macos_path.read_text(encoding="utf-8")

    codeql_shas: set[str] = set()
    for wf_path in sorted(wf_dir.glob("*.yml")):
        wf_text = wf_path.read_text(encoding="utf-8")
        for um in _USES_RE.finditer(wf_text):
            act_name, act_ref = um.group(1), um.group(2)
            if not _SHA_RE.match(act_ref):
                errors.append(f"{wf_path}: action {act_name}@{act_ref} is not pinned to a 40-char SHA")
            if act_name.startswith("github/codeql-action/"):
                codeql_shas.add(act_ref)
        for job_name, job_body in _split_jobs(wf_text).items():
            if not _TIMEOUT_RE.search(job_body):
                errors.append(f"{wf_path}: job '{job_name}' missing timeout-minutes")

    if len(codeql_shas) > 1:
        errors.append(
            f"{sec_path}: github/codeql-action/* sub-actions must share one commit SHA, found {sorted(codeql_shas)}"
        )

    dependabot_path = root / ".github" / "dependabot.yml"
    if dependabot_path.is_file():
        dep_text = dependabot_path.read_text(encoding="utf-8")
        if "groups:" not in dep_text:
            errors.append(
                f"{dependabot_path}: missing 'groups:' entry to keep github/codeql-action/* updates together"
            )

    ci_jobs = _split_jobs(ci_text)
    gate_body = ci_jobs.get("ci-gatekeeper", "")
    if not gate_body:
        errors.append(f"{ci_path}: missing ci-gatekeeper job")
    else:
        if "needs.*.result" in gate_body:
            errors.append(f"{ci_path}: ci-gatekeeper must not use broken 'needs.*.result' expression")
        other_jobs = [name for name in ci_jobs if name != "ci-gatekeeper"]
        needs_m = re.search(r"^    needs:[ \t]*\n((?:      -[ \t]+[a-z0-9_-]+[ \t]*\n?)+)", gate_body, re.MULTILINE)
        needs_set = set(re.findall(r"-\s+([a-z0-9_-]+)", needs_m.group(1))) if needs_m else set()
        for job_name in other_jobs:
            if job_name not in needs_set:
                errors.append(f"{ci_path}: ci-gatekeeper needs missing '{job_name}'")
            if f"needs.{job_name}.result != 'success'" not in gate_body:
                errors.append(
                    f"{ci_path}: ci-gatekeeper missing explicit check \"needs.{job_name}.result != 'success'\""
                )

    for token in (
        'STRICT_LINT: "1"',
        'STRICT_TESTS: "1"',
        'IDE_TEST_RACE: "1"',
        "make format-check",
        "make tidy-check",
        "make lint",
        "make test",
    ):
        if token not in ci_text:
            errors.append(f"{ci_path}: missing required CI gate '{token}'")

    sec_jobs = _split_jobs(sec_text)
    secret_body = sec_jobs.get("secret-scan", "")
    if not secret_body:
        errors.append(f"{sec_path}: missing secret-scan job")
    elif "sha256sum -c" not in secret_body:
        errors.append(f"{sec_path}: secret-scan job must verify archive checksum with 'sha256sum -c'")

    if "govulncheck" not in sec_jobs:
        errors.append(f"{sec_path}: missing govulncheck job")

    codeql_body = sec_jobs.get("codeql", "")
    if not codeql_body:
        errors.append(f"{sec_path}: missing codeql job")
    else:
        for lang in ("go", "python", "actions"):
            if not re.search(rf"\b{lang}\b", codeql_body):
                errors.append(f"{sec_path}: codeql job missing language '{lang}'")

    if 'STRICT_TESTS: "1"' not in macos_text:
        errors.append(f"{macos_path}: missing required macOS CI gate 'STRICT_TESTS: \"1\"'")

    go_versions: dict[str, set[str]] = {}
    go_mod_path = root / "go.mod"
    if go_mod_path.is_file():
        gm_match = _GO_MOD_RE.search(go_mod_path.read_text(encoding="utf-8"))
        go_versions["go.mod"] = {gm_match.group(1)} if gm_match else set()
    else:
        errors.append(f"{go_mod_path}: missing go.mod")

    mise_lock_path = root / "mise.lock"
    if mise_lock_path.is_file():
        ml_match = _MISE_GO_RE.search(mise_lock_path.read_text(encoding="utf-8"))
        go_versions["mise.lock"] = {ml_match.group(1)} if ml_match else set()
    else:
        errors.append(f"{mise_lock_path}: missing mise.lock")

    go_versions[str(ci_path.name)] = set(_GO_VER_RE.findall(ci_text))
    go_versions[str(sec_path.name)] = set(_GO_VER_RE.findall(sec_text))
    go_versions[str(macos_path.name)] = set(_GO_VER_RE.findall(macos_text))

    all_vers: set[str] = set()
    for src_name, vers in go_versions.items():
        if not vers:
            errors.append(f"{src_name}: missing Go version declaration")
        else:
            all_vers.update(vers)
    if len(all_vers) > 1:
        summary = ", ".join(f"{k}={sorted(v)}" for k, v in sorted(go_versions.items()))
        errors.append(f"Go version mismatch across repo files: {summary}")

    return errors


def main(argv: list[str] | None = None) -> int:
    args = sys.argv[1:] if argv is None else argv
    target = args[0] if args else "."
    errs = lint_workflows(target)
    if errs:
        for err in errs:
            print(err, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())

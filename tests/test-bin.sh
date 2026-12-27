#!/usr/bin/env bash
# Test suite for user binaries (bin/ -> ~/.local/bin/) and compatibility shims

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# shellcheck source=/dev/null
. "$SCRIPT_DIR/tests/test-helper.sh"

echo "========================================"
echo "Running User Binaries & Shims Tests"
echo "========================================"

# Test 1: Module and CLI script syntax check
echo -e "\n[1/8] Checking module and bin syntax..."
assert_script_syntax "$SCRIPT_DIR/setup/modules/20-bin.sh" "setup/modules/20-bin.sh"

for f in "$SCRIPT_DIR"/bin/*; do
    [ -f "$f" ] && assert_script_syntax "$f" "$(basename "$f")"
done

for py_mod in "$SCRIPT_DIR"/libexec/*_lib/*.py; do
    [ -f "$py_mod" ] && assert_script_syntax "$py_mod" "${py_mod#"$SCRIPT_DIR"/}"
done

# Test 2: Symlink creation into temporary HOME
echo -e "\n[2/8] Testing binaries symlinking into ~/.local/bin..."
TEMP_HOME="$(mktemp -d)"
TEMP_HOME="$(cd -P "$TEMP_HOME" && pwd -P)"
TMUX_TEST_TMPDIR=$(mktemp -d)
QUIT_TMPDIR=""
MOUSE_TMPDIR=""
export TMUX_TMPDIR="$TMUX_TEST_TMPDIR"
export _ZO_DATA_DIR="$TEMP_HOME/zoxide"
mkdir -p "$_ZO_DATA_DIR"
# Tear down the isolated tmux servers (by their explicit sockets, never via $TMUX) even when a check aborts
# or the run is interrupted, so no test server or Editor outlives the suite
cleanup_test_bin() {
    local dir
    for dir in "$TMUX_TEST_TMPDIR" "$QUIT_TMPDIR" "$MOUSE_TMPDIR"; do
        if [ -n "$dir" ]; then
            TMUX="" TMUX_PANE="" tmux -S "$dir/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
            rm -rf "$dir"
        fi
    done
    rm -rf "$TEMP_HOME"
    _hs_cleanup_test_runtime_dir
}
trap cleanup_test_bin EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

HOME="$TEMP_HOME" "$SCRIPT_DIR/setup/modules/20-bin.sh" >/dev/null 2>&1

for f in "$SCRIPT_DIR"/bin/*; do
    if [ -f "$f" ]; then
        name="$(basename "$f")"
        assert_symlink "$TEMP_HOME/.local/bin/$name" "$SCRIPT_DIR/bin/$name" "Symlinked: $name"
    fi
done

# Test 3: Compatibility shims (fdfind -> fd, batcat -> bat)
echo -e "\n[3/8] Testing Debian tool compatibility shims..."
TEMP_SHIM_DIR=$(mktemp -d)
touch "$TEMP_SHIM_DIR/fdfind" "$TEMP_SHIM_DIR/batcat"
chmod +x "$TEMP_SHIM_DIR/fdfind" "$TEMP_SHIM_DIR/batcat"

TEMP_SHIM_HOME=$(mktemp -d)
(
    PATH="$TEMP_SHIM_DIR:$PATH"
    HOME="$TEMP_SHIM_HOME"
    "$SCRIPT_DIR/setup/modules/20-bin.sh" >/dev/null 2>&1
)

assert_symlink "$TEMP_SHIM_HOME/.local/bin/fd" "$TEMP_SHIM_DIR/fdfind" "Created fd shim for fdfind"
assert_symlink "$TEMP_SHIM_HOME/.local/bin/bat" "$TEMP_SHIM_DIR/batcat" "Created bat shim for batcat"

rm -rf "$TEMP_SHIM_DIR" "$TEMP_SHIM_HOME"

# Test 4: Uninstallation of binaries and shims
echo -e "\n[4/8] Testing binaries uninstallation..."
HOME="$TEMP_HOME" "$SCRIPT_DIR/setup/modules/99-uninstall.sh" bin >/dev/null 2>&1

all_bin_unlinked=true
for f in "$SCRIPT_DIR"/bin/*; do
    if [ -f "$f" ]; then
        name="$(basename "$f")"
        if [ -L "$TEMP_HOME/.local/bin/$name" ]; then
            all_bin_unlinked=false
            fail "Unlink check" "$TEMP_HOME/.local/bin/$name is still linked"
        fi
    fi
done

if [ "$all_bin_unlinked" = true ]; then
    pass "All managed user binaries successfully removed by uninstaller"
fi

# Verify setup/modules/20-bin.sh and setup/modules/99-uninstall.sh keep bin/ pure and ignore any non-file subdirectories
TEMP_MOD_BIN_REPO="$(make_sandbox_dir)"
TEMP_MOD_BIN_HOME="$(make_sandbox_dir)"
mkdir -p "$TEMP_MOD_BIN_REPO/setup/modules" "$TEMP_MOD_BIN_REPO/bin/nested_dir"
ln -s "$SCRIPT_DIR/setup/lib" "$TEMP_MOD_BIN_REPO/setup/lib"
cp "$SCRIPT_DIR/setup/modules/20-bin.sh" "$SCRIPT_DIR/setup/modules/99-uninstall.sh" "$TEMP_MOD_BIN_REPO/setup/modules/"
chmod +x "$TEMP_MOD_BIN_REPO/setup/modules/20-bin.sh" "$TEMP_MOD_BIN_REPO/setup/modules/99-uninstall.sh"
write_mock_bin "$TEMP_MOD_BIN_REPO/bin" "ide" "exit 0"
write_mock_bin "$TEMP_MOD_BIN_REPO/bin" "theme" "exit 0"
printf '# non-executable subdir file\n' > "$TEMP_MOD_BIN_REPO/bin/nested_dir/helper.txt"
HOME="$TEMP_MOD_BIN_HOME" "$TEMP_MOD_BIN_REPO/setup/modules/20-bin.sh" >/dev/null 2>&1
if [ -L "$TEMP_MOD_BIN_HOME/.local/bin/ide" ] && [ -L "$TEMP_MOD_BIN_HOME/.local/bin/theme" ] && \
   [ ! -e "$TEMP_MOD_BIN_HOME/.local/bin/nested_dir" ] && [ ! -L "$TEMP_MOD_BIN_HOME/.local/bin/nested_dir" ]; then
    HOME="$TEMP_MOD_BIN_HOME" "$TEMP_MOD_BIN_REPO/setup/modules/99-uninstall.sh" bin >/dev/null 2>&1
    if [ ! -L "$TEMP_MOD_BIN_HOME/.local/bin/ide" ] && [ ! -L "$TEMP_MOD_BIN_HOME/.local/bin/theme" ]; then
        pass "setup/modules/20-bin.sh and setup/modules/99-uninstall.sh link and clean top-level executables while ignoring subdirectories"
    else
        fail "setup/modules/99-uninstall.sh bin cleanup" "Expected ide and theme symlinks to be removed"
    fi
else
    fail "setup/modules/20-bin.sh bin linking" "Expected only regular bin/* executables linked without nested directories"
fi

# Test 5: bin/sum process substitution and whitespace-padded delimited columns
echo -e "\n[5/8] Testing bin/sum edge cases (process substitution & padded columns)..."
SUM_PROC_OUT="$("$SCRIPT_DIR/bin/sum" -k 5 <(printf "r1 c2 c3 c4 10\nr2 c2 c3 c4 25\n"))"
assert_eq "$SUM_PROC_OUT" "35" "bin/sum supports process substitution (<(cmd)) with column selection (-k 5)"

SUM_PAD_OUT="$(printf "alpha | 12.5 \r\nbeta | 27.5 \r\n" | "$SCRIPT_DIR/bin/sum" -d '|' -k 2)"
assert_eq "$SUM_PAD_OUT" "40" "bin/sum trims whitespace and CR around delimited columns (-d '|' -k 2)"

COMMA_FILE="$TEMP_HOME/data,1.txt"
printf "15\n25\n" > "$COMMA_FILE"
SUM_COMMA_FILE_OUT="$("$SCRIPT_DIR/bin/sum" "$COMMA_FILE")"
assert_eq "$SUM_COMMA_FILE_OUT" "40" "bin/sum reads files whose paths contain commas"

SUM_NUM_ARGS_OUT="$("$SCRIPT_DIR/bin/sum" 10 -2.5 +7.5)"
assert_eq "$SUM_NUM_ARGS_OUT" "15" "bin/sum sums direct signed numeric CLI tokens"

sum_missing_stdout=""
sum_missing_stderr=""
if sum_missing_stdout="$("$SCRIPT_DIR/bin/sum" "$TEMP_HOME/no-such-file.txt" 2>"$TEMP_HOME/sum_missing.err")"; then
    fail "bin/sum nonexistent file argument" "Expected non-zero exit on nonexistent file, got stdout='$sum_missing_stdout'"
else
    sum_missing_stderr="$(cat "$TEMP_HOME/sum_missing.err")"
    if [ -z "$sum_missing_stdout" ] && grep -Fq "Error:" <<< "$sum_missing_stderr" && \
       ! "$SCRIPT_DIR/bin/sum" "$TEMP_HOME" >/dev/null 2>&1; then
        pass "bin/sum fails with non-zero exit and stderr diagnostic on nonexistent or directory arguments instead of printing 0"
    else
        fail "bin/sum error output" "Expected empty stdout and Error stderr, got stdout='$sum_missing_stdout' stderr='$sum_missing_stderr'"
    fi
fi

# Standalone gen-passwd, sum file-collision/summary-stats, and repeat-until-success edge cases
passwd_symbols=$("$SCRIPT_DIR/bin/gen-passwd" -s 32)
if [ "${#passwd_symbols}" -eq 32 ] && [[ ! "$passwd_symbols" =~ [0-9a-zA-Z[:space:]] ]]; then
    pass "gen-passwd -s generates pure symbols without numbers or letters"
else
    fail "gen-passwd -s symbol generation" "Generated unexpected characters: $passwd_symbols"
fi

passwd_upper=$("$SCRIPT_DIR/bin/gen-passwd" -u 32)
if [ "${#passwd_upper}" -eq 32 ] && [[ "$passwd_upper" =~ ^[A-Z]+$ ]]; then
    pass "gen-passwd -u generates only uppercase letters"
else
    fail "gen-passwd -u generation" "Generated unexpected characters: $passwd_upper"
fi

passwd_lower=$("$SCRIPT_DIR/bin/gen-passwd" -l 32)
if [ "${#passwd_lower}" -eq 32 ] && [[ "$passwd_lower" =~ ^[a-z]+$ ]]; then
    pass "gen-passwd -l generates only lowercase letters"
else
    fail "gen-passwd -l generation" "Generated unexpected characters: $passwd_lower"
fi

passwd_nums=$("$SCRIPT_DIR/bin/gen-passwd" -n 32)
if [ "${#passwd_nums}" -eq 32 ] && [[ "$passwd_nums" =~ ^[0-9]+$ ]]; then
    pass "gen-passwd -n generates only digits"
else
    fail "gen-passwd -n generation" "Generated unexpected characters: $passwd_nums"
fi

passwd_sym_num=$("$SCRIPT_DIR/bin/gen-passwd" -s -n 32)
if [ "${#passwd_sym_num}" -eq 32 ] && [[ ! "$passwd_sym_num" =~ [a-zA-Z[:space:]] ]]; then
    pass "gen-passwd -s -n generates symbols and numbers without letters"
else
    fail "gen-passwd -s -n generation" "Generated unexpected characters: $passwd_sym_num"
fi

passwd_alnum=$("$SCRIPT_DIR/bin/gen-passwd" -u -l -n 40)
if [ "${#passwd_alnum}" -eq 40 ] && [[ "$passwd_alnum" =~ ^[A-Za-z0-9]+$ ]]; then
    pass "gen-passwd -u -l -n 40 generates 40-char alphanumeric strings"
else
    fail "gen-passwd -u -l -n 40 generation" "Generated unexpected characters or length: $passwd_alnum"
fi

if ! "$SCRIPT_DIR/bin/gen-passwd" 0 >/dev/null 2>&1; then
    pass "gen-passwd rejects non-positive length"
else
    fail "gen-passwd 0" "Command accepted length 0"
fi

if ! "$SCRIPT_DIR/bin/gen-passwd" abc >/dev/null 2>&1; then
    pass "gen-passwd rejects non-numeric length"
else
    fail "gen-passwd abc" "Command accepted non-numeric length"
fi

TEMP_SUM_DIR=$(mktemp -d)
touch "$TEMP_SUM_DIR/1"
touch "$TEMP_SUM_DIR/10K"
sum_out=$(cd "$TEMP_SUM_DIR" && "$SCRIPT_DIR/bin/sum" 1 2 3)
if [ "$sum_out" = "6" ]; then
    pass "sum correctly treats numeric args as numbers even when matching file exists"
else
    fail "sum numeric file collision" "Expected 6, got $sum_out"
fi

sum_human_out=$(cd "$TEMP_SUM_DIR" && "$SCRIPT_DIR/bin/sum" -H -f '%.0f' 10K 5M)
if [ "$sum_human_out" = "5253120" ]; then
    pass "sum -H correctly sums human-readable suffixes even when matching file exists"
else
    fail "sum human suffix collision" "Expected 5253120, got $sum_human_out"
fi

printf '5' > "$TEMP_SUM_DIR/no_nl.txt"
sum_delim_out=$("$SCRIPT_DIR/bin/sum" -d ',' '1,2,3' '4,5,6')
sum_csv_pos_out=$("$SCRIPT_DIR/bin/sum" 1,2,3,4,5)
sum_stats_out=$("$SCRIPT_DIR/bin/sum" -s 5 10 15 20)
if [ "$sum_csv_pos_out" != "15" ] || ! grep -Fq "mean: 12.5" <<< "$sum_stats_out" || ! grep -Fq "sum: 50" <<< "$sum_stats_out"; then
    fail "sum csv positional / summary stats" "Expected 15 and summary stats, got csv=$sum_csv_pos_out stats=$sum_stats_out"
fi
sum_col_delim_out=$("$SCRIPT_DIR/bin/sum" -d ':' -k 2 'a:10' 'b:20')
sum_neg_out=$("$SCRIPT_DIR/bin/sum" -5 10)
sum_flag_neg_out=$("$SCRIPT_DIR/bin/sum" -a -5 15)
sum_tdot_out=$("$SCRIPT_DIR/bin/sum" 5. 10)
sum_tdot_h_out=$("$SCRIPT_DIR/bin/sum" -H 5.K)
sum_mixed_nonl_out=$("$SCRIPT_DIR/bin/sum" "$TEMP_SUM_DIR/no_nl.txt" 10)
if [ "$sum_delim_out" = "21" ] && \
   [ "$sum_col_delim_out" = "30" ] && \
   [ "$sum_neg_out" = "5" ] && \
   [ "$sum_flag_neg_out" = "5" ] && \
   [ "$sum_tdot_out" = "15" ] && \
   [ "$sum_tdot_h_out" = "5120" ] && \
   [ "$sum_mixed_nonl_out" = "15" ] && \
   ! "$SCRIPT_DIR/bin/sum" "$TEMP_SUM_DIR/missing.txt" >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/sum" -d ',' "$TEMP_SUM_DIR/missing.csv" >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/sum" -d ':' -k 2 "$TEMP_SUM_DIR/no:such:file" >/dev/null 2>&1; then
    pass "sum handles -d/-k inline delimited arguments, leading negative numbers, trailing-dot floats/units, no-newline files, and errors on nonexistent files"
else
    fail "sum edge cases" "Unexpected results: delim=$sum_delim_out col=$sum_col_delim_out neg=$sum_neg_out/$sum_flag_neg_out tdot=$sum_tdot_out/$sum_tdot_h_out nonl=$sum_mixed_nonl_out"
fi
rm -rf "$TEMP_SUM_DIR"

if "$SCRIPT_DIR/bin/repeat-until-success" -n 2 -s 0 true >/dev/null 2>&1 && \
   "$SCRIPT_DIR/bin/repeat-until-success" -n 2 -d 0 true >/dev/null 2>&1; then
    pass "repeat-until-success succeeds immediately when command succeeds (-s 0 and -d 0)"
else
    fail "repeat-until-success true" "Command failed unexpectedly"
fi

if ! "$SCRIPT_DIR/bin/repeat-until-success" -n 2 -s 0 false >/dev/null 2>&1; then
    pass "repeat-until-success exits non-zero when max retries are exceeded"
else
    fail "repeat-until-success false" "Command was expected to fail"
fi

if ! "$SCRIPT_DIR/bin/repeat-until-success" -n 0 -s 0 true >/dev/null 2>&1; then
    pass "repeat-until-success rejects non-positive max attempts"
else
    fail "repeat-until-success -n 0" "Command accepted invalid attempt count"
fi

if ! "$SCRIPT_DIR/bin/repeat-until-success" -n 1 -s -1 true >/dev/null 2>&1; then
    pass "repeat-until-success rejects negative sleep seconds"
else
    fail "repeat-until-success -s -1" "Command accepted negative sleep duration"
fi

# Phase 1 security & correctness regressions for repeat-until-success, gen-passwd, and sum
rus_rc=0
rus_out="$("$SCRIPT_DIR/bin/repeat-until-success" -n 1 -d 0 sh -c 'echo out; exit 42' 2>"$TEMP_HOME/rus.err")" || rus_rc=$?
rus_err="$(cat "$TEMP_HOME/rus.err" 2>/dev/null || true)"
if [ "$rus_rc" -eq 42 ] && [ "$rus_out" = "out" ] && grep -Fq "cmd failed with status 42" <<< "$rus_err" && \
   "$SCRIPT_DIR/bin/repeat-until-success" -n 08 -d 00 true >/dev/null 2>&1; then
    pass "repeat-until-success preserves exit code 42, routes diagnostics to stderr, and handles base-10 leading zeros"
else
    fail "repeat-until-success regressions" "rc=$rus_rc out='$rus_out' err='$rus_err'"
fi

gp_08="$("$SCRIPT_DIR/bin/gen-passwd" 08)"
gp_016="$("$SCRIPT_DIR/bin/gen-passwd" 016)"
if [ "${#gp_08}" -eq 8 ] && [ "${#gp_016}" -eq 16 ] && \
   ! "$SCRIPT_DIR/bin/gen-passwd" 16 extra >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/gen-passwd" -t 16 >/dev/null 2>&1; then
    pass "gen-passwd handles base-10 leading zeros (08, 016), rejects extra args, and omits -t xtrace"
else
    fail "gen-passwd regressions" "len08=${#gp_08} len016=${#gp_016}"
fi

TEMP_SUM_SEC="$(mktemp -d)"
printf '10\n20\n' > "$TEMP_SUM_SEC/sum=999"
sum_eq_out="$(cd "$TEMP_SUM_SEC" && "$SCRIPT_DIR/bin/sum" 'sum=999')"
sum_bytes_out="$("$SCRIPT_DIR/bin/sum" -H -f '%.0f' 512B 1K)"
rm -rf "$TEMP_SUM_SEC"
if [ "$sum_eq_out" = "30" ] && [ "$sum_bytes_out" = "1536" ] && \
   ! "$SCRIPT_DIR/bin/sum" -f '%s%s' 1 2 >/dev/null 2>&1; then
    pass "sum reads files containing '=', handles plain B suffix, and rejects invalid -f format strings"
else
    fail "sum security regressions" "eq='$sum_eq_out' bytes='$sum_bytes_out'"
fi

# Test 6: bin/ide CLI validation & headless tmux session orchestration
echo -e "\n[6/8] Testing bin/ide workspace launcher..."
IDE_HELP="$(IDE_PY_BIN="$(command -v python3)" "$SCRIPT_DIR/bin/ide" --help)"
IDE_SEND_HELP="$("$SCRIPT_DIR/bin/ide" send --help)"
IDE_LIST_HELP="$("$SCRIPT_DIR/bin/ide" list --help)"
if grep -q -- '--2pane' <<< "$IDE_HELP" && \
   grep -q -- '--agent' <<< "$IDE_HELP" && \
   grep -q -- '--detach' <<< "$IDE_HELP" && \
   grep -Fq -- 'open [-p | --preview] <FILE>[:LINE]' <<< "$IDE_HELP" && \
   grep -Fq -- 'quit [-f | --force]' <<< "$IDE_HELP" && \
   grep -q -- 'switch' <<< "$IDE_HELP" && \
   grep -q -- 'new' <<< "$IDE_HELP" && \
   grep -q -- 'dir' <<< "$IDE_HELP" && \
   grep -q -- 'agent' <<< "$IDE_HELP" && \
   grep -q -- 'send' <<< "$IDE_HELP" && \
   grep -q -- '--plain' <<< "$IDE_HELP" && \
   grep -q -- '--json' <<< "$IDE_HELP" && \
   grep -q -- 'monitor' <<< "$IDE_HELP" && \
   grep -q -- 'keys' <<< "$IDE_HELP" && \
   grep -q -- 'next' <<< "$IDE_HELP" && \
   grep -q -- 'state' <<< "$IDE_HELP" && \
   grep -q -- '--message' <<< "$IDE_HELP" && \
   grep -q -- 'ack' <<< "$IDE_HELP" && \
   grep -q -- 'pr' <<< "$IDE_HELP" && \
   grep -q -- '--switch' <<< "$IDE_SEND_HELP" && \
   grep -q -- '--stdin' <<< "$IDE_SEND_HELP" && \
   grep -q -- '--json' <<< "$IDE_LIST_HELP" && \
   grep -q -- 'IDE_NOTIFY' <<< "$IDE_HELP" && \
   grep -q -- 'IDE_WORKSPACE_PARENT' <<< "$IDE_HELP" && \
   grep -q -- 'IDE_WORKSPACE_DIRS' <<< "$IDE_HELP" && \
   grep -q -- 'ide_create_workspace' <<< "$IDE_HELP" && \
   grep -q -- 'ide_workspace_dirs' <<< "$IDE_HELP" && \
   grep -q -- 'ide_resolve_workspace' <<< "$IDE_HELP" && \
   grep -q -- 'ide_notify' <<< "$IDE_HELP" && \
   grep -q -- 'ide_vcs_summary' <<< "$IDE_HELP" && \
   ! grep -q -- '_internal' <<< "$IDE_HELP" && \
   ! grep -q -- '--3pane' <<< "$IDE_HELP" && \
   ! grep -q -- '--on-bell' <<< "$IDE_HELP"; then
    pass "bin/ide --help and <cmd> --help display launch flags, 16 subcommands, list --plain/--json, send --switch, IDE_NOTIFY, IDE_WORKSPACE_PARENT, IDE_WORKSPACE_DIRS, and links.sh hooks while hiding _internal"
else
    fail "bin/ide --help" "Expected launch flags, 16 subcommands, subcommand --help, IDE_NOTIFY, IDE_WORKSPACE_PARENT, IDE_WORKSPACE_DIRS, and links.sh hooks (without _internal, --3pane, or --on-bell) in bin/ide --help output"
fi

IDE_KEYS_OUT="$("$SCRIPT_DIR/bin/ide" keys)"
IDE_KEYS_COMPACT_OUT="$(COLUMNS=78 LINES=22 "$SCRIPT_DIR/bin/ide" keys)"
IDE_KEYS_COMPOUND_OUT="$("$SCRIPT_DIR/bin/ide" --2pane keys)"
IDE_KEYS_PTY_OK="$(python3 - "$SCRIPT_DIR/bin/ide" <<'PY'
import fcntl, os, pty, re, select, struct, subprocess, sys, termios, time
ide_bin = sys.argv[1]
def set_ctty(sfd):
    os.setsid()
    fcntl.ioctl(sfd, termios.TIOCSCTTY, 0)

def wait_noncanon(fd, deadline):
    while time.monotonic() < deadline:
        try:
            if not (termios.tcgetattr(fd)[3] & termios.ICANON):
                return True
        except OSError:
            return False
        time.sleep(0.005)
    return False

for winsz, expect_marker in (
    (struct.pack("HHHH", 34, 108, 0, 0), b"Ack attention or open PR"),
    (struct.pack("HHHH", 24, 80, 0, 0), b"Ctrl+y/o / Alt+r"),
):
    mfd, sfd = pty.openpty()
    fcntl.ioctl(sfd, termios.TIOCSWINSZ, winsz)
    proc = subprocess.Popen(
        [ide_bin, "keys"],
        stdin=sfd, stdout=sfd, stderr=sfd, close_fds=True,
        preexec_fn=lambda sfd=sfd: set_ctty(sfd),
    )
    os.close(sfd)
    out = b""
    deadline = time.monotonic() + 4.0
    while b"a   (copy-mode)" not in out and time.monotonic() < deadline:
        r, _, _ = select.select([mfd], [], [], 0.05)
        if r:
            out += os.read(mfd, 4096)
    wait_noncanon(mfd, deadline)
    os.write(mfd, b"q")
    proc.wait(timeout=4.0)
    os.close(mfd)
    if expect_marker not in out:
        print(f"FAIL:missing_{expect_marker.decode()}")
        sys.exit(0)

for close_seq in (b"q", b"Q", b"?", b" ", b"\r", b"\x1b", b"\x1b?", b"\x1b[27u", b"\x1b[63;3u", b"\x1bOP", b"\x1b[11~", b"\x03", b"\x04"):
    mfd, sfd = pty.openpty()
    proc = subprocess.Popen(
        [ide_bin, "keys"],
        stdin=sfd, stdout=sfd, stderr=sfd, close_fds=True,
        preexec_fn=lambda sfd=sfd: set_ctty(sfd),
    )
    os.close(sfd)
    out = b""
    deadline = time.monotonic() + 4.0
    while b"a   (copy-mode)" not in out and time.monotonic() < deadline:
        r, _, _ = select.select([mfd], [], [], 0.05)
        if r:
            out += os.read(mfd, 4096)
    wait_noncanon(mfd, deadline)
    os.write(mfd, b"\x1b[A")
    time.sleep(0.05)
    wait_noncanon(mfd, time.monotonic() + 2.0)
    if proc.poll() is not None:
        os.close(mfd)
        print("FAIL:closed_on_arrow")
        sys.exit(0)
    os.write(mfd, close_seq)
    rc = proc.wait(timeout=4.0)
    os.close(mfd)
    if rc != 0:
        print(f"FAIL:seq={close_seq!r}:rc={rc}")
        sys.exit(0)
print("OK")
PY
)"
IDE_KEYS_DEFS=0
for _ide_src_f in "$SCRIPT_DIR/bin/ide" "$SCRIPT_DIR"/internal/keys/*.go; do
    [ -f "$_ide_src_f" ] || continue
    _cnt="$(grep -Ec '^[[:space:]]*func[[:space:]]+Render\(' "$_ide_src_f" || true)"
    IDE_KEYS_DEFS=$((IDE_KEYS_DEFS + _cnt))
done
unset _ide_src_f _cnt

if grep -Fq "IDE Workspace & Editor Keybindings" <<< "$IDE_KEYS_OUT" && \
   [ "$IDE_KEYS_OUT" = "$IDE_KEYS_COMPOUND_OUT" ] && \
   ! "$SCRIPT_DIR/bin/ide" keys --unknown-flag >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/ide" --agent invalid-agent keys >/dev/null 2>&1 && \
   grep -Fq "Alt+h / j / k / l" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Alt+w / Prefix+w" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Alt+n / Alt+o" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Ctrl+y / o (Alt+w)" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Alt+r     (Alt+w)" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Tab/Ctrl+x (Alt+w)" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Alt+u / Prefix+v" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Prefix+| / -" <<< "$IDE_KEYS_OUT" && \
   grep -Fq ":IdeSend [session]" <<< "$IDE_KEYS_OUT" && \
   grep -Fq ":IdeSend! [sess]" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Ctrl+y / o (Alt+w)" <<< "${IDE_KEYS_OUT%%FILE TREE*}" && \
   grep -Fq ":IdeSend [session]" <<< "${IDE_KEYS_OUT#*SEND TO AI PROMPT}" && \
   grep -Fq "Alt+Shift+W" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Alt+Shift+Arr/Drag" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "System monitor (Prefix+m)" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Click top bar" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Alt+Shift+A/E/T" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Space gs / a / t" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Space a / A (Vis)" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Space il / if" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Space ia / id" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "a   (copy-mode)" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "mini.files" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "h/l or Left/Right" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Space m" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Mouse4/5 / Ctrl+o/i" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Alt+? / Prefix+?" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Alt+l / h (Alt+w)" <<< "$IDE_KEYS_OUT" && \
   grep -Fq "Switch (Tab=multi)" <<< "$IDE_KEYS_COMPACT_OUT" && \
   grep -Fq "Ctrl+y/o / Alt+r" <<< "$IDE_KEYS_COMPACT_OUT" && \
   grep -Fq "Alt+Shift+Arrows" <<< "$IDE_KEYS_COMPACT_OUT" && \
   grep -Fq "Alt+Shift+M" <<< "$IDE_KEYS_COMPACT_OUT" && \
   ! grep -Fq $'\033[' <<< "$(NO_COLOR=1 "$SCRIPT_DIR/bin/ide" keys)" && \
   ! grep -Fq "" <<< "$(TERM=xterm-256color IDE_NERD_FONTS=0 "$SCRIPT_DIR/bin/ide" keys)" && \
   grep -Fq "" <<< "$(TERM=xterm-256color IDE_NERD_FONTS=1 IDE_ASCII=0 "$SCRIPT_DIR/bin/ide" keys)" && \
   grep -Fq $'\033[1m' <<< "$(TERM=dumb "$SCRIPT_DIR/bin/ide" keys)" && \
   grep -Fq $'\033[38;5;' <<< "$(TERM=screen-256color COLORTERM=256color "$SCRIPT_DIR/bin/ide" keys)" && \
   [ "$(printf '%s\n' "$IDE_KEYS_OUT" | wc -l | tr -d ' ')" -le 30 ] && \
   [ "$(python3 -c 'import re,sys; print(max(len(re.sub(r"\x1b\[[0-9;]*m","",l)) for l in sys.stdin.read().splitlines()))' <<< "$IDE_KEYS_OUT")" -le 104 ] && \
   [ "$(printf '%s\n' "$IDE_KEYS_COMPACT_OUT" | wc -l | tr -d ' ')" -le 22 ] && \
   [ "$(python3 -c 'import re,sys; print(max(len(re.sub(r"\x1b\[[0-9;]*m","",l)) for l in sys.stdin.read().splitlines()))' <<< "$IDE_KEYS_COMPACT_OUT")" -le 76 ] && \
   [ "$IDE_KEYS_DEFS" -eq 1 ] && \
   [ "$IDE_KEYS_PTY_OK" = "OK" ]; then
    pass "bin/ide keys renders responsive 108x34 spacious (<=104x30) and 80x24 compact (<=76x22) Solarized Dark 2-column keybinding cheatsheets and drains multi-byte escape sequences on PTY"
else
    fail "bin/ide keys" "Missing expected keybinding sections, duplicate show_keys_cheatsheet() ($IDE_KEYS_DEFS), line overflow, or PTY key handling failed ($IDE_KEYS_PTY_OK)"
fi

if ! "$SCRIPT_DIR/bin/ide" --unknown-flag >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/ide" --on-bell >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/ide" --3pane >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/ide" --sessions >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/ide" state >/dev/null 2>&1 && \
   ! "$SCRIPT_DIR/bin/ide" state bogus >/dev/null 2>&1 && \
   TMUX="" TMUX_PANE="" "$SCRIPT_DIR/bin/ide" state running >/dev/null 2>&1 && \
   TMUX="" TMUX_PANE="" "$SCRIPT_DIR/bin/ide" next >/dev/null 2>&1; then
    pass "bin/ide rejects unknown/retired flags and invalid state values while treating state and next outside tmux as safe exit-0 no-ops"
else
    fail "bin/ide flag validation" "Expected non-zero on unknown/retired flags or invalid state and exit-0 outside tmux for state/next"
fi

MON_TEST_DIR="$(make_sandbox_dir)"
ln -sf "$(command -v bash)" "$MON_TEST_DIR/bash"
for m_cmd in btop htop top; do
    write_mock_bin "$MON_TEST_DIR" "$m_cmd" "echo 'MONITOR:$m_cmd'"
done
MON_PY_BIN="$(command -v python3)"
mon_out_1="$(IDE_STRICT_PATH=1 IDE_PY_BIN="$MON_PY_BIN" PATH="$MON_TEST_DIR" "$SCRIPT_DIR/bin/ide" monitor)"
mon_out_1c="$(IDE_STRICT_PATH=1 IDE_PY_BIN="$MON_PY_BIN" PATH="$MON_TEST_DIR" "$SCRIPT_DIR/bin/ide" --2pane monitor)"
rm -f "$MON_TEST_DIR/btop"
mon_out_2="$(IDE_STRICT_PATH=1 IDE_PY_BIN="$MON_PY_BIN" PATH="$MON_TEST_DIR" "$SCRIPT_DIR/bin/ide" monitor)"
rm -f "$MON_TEST_DIR/htop"
mon_out_3="$(IDE_STRICT_PATH=1 IDE_PY_BIN="$MON_PY_BIN" PATH="$MON_TEST_DIR" "$SCRIPT_DIR/bin/ide" monitor)"
rm -f "$MON_TEST_DIR/top"
if [ "$mon_out_1" = "MONITOR:btop" ] && [ "$mon_out_1c" = "MONITOR:btop" ] && \
   [ "$mon_out_2" = "MONITOR:htop" ] && [ "$mon_out_3" = "MONITOR:top" ] && \
   ! IDE_STRICT_PATH=1 IDE_PY_BIN="$MON_PY_BIN" PATH="$MON_TEST_DIR" "$SCRIPT_DIR/bin/ide" monitor >/dev/null 2>&1; then
    pass "bin/ide monitor resolves system monitor in strict btop -> htop -> top fallback order and fails cleanly when none are installed"
else
    fail "bin/ide monitor fallback" "Expected btop -> htop -> top fallback, got 1='$mon_out_1' 1c='$mon_out_1c' 2='$mon_out_2' 3='$mon_out_3'"
fi
rm -rf "$MON_TEST_DIR"

assert_cmd_fails "bin/ide rejects invalid _internal swap directions (enforces left, right, up, down)" "$SCRIPT_DIR/bin/ide" _internal swap diagonal
assert_cmd_fails "bin/ide rejects non-existent workspace directory" "$SCRIPT_DIR/bin/ide" "$TEMP_HOME/does-not-exist-dir"
assert_cmd_fails "bin/ide rejects unsupported --agent values (enforces agy, claude, codex)" "$SCRIPT_DIR/bin/ide" --agent invalid-agent "$TEMP_HOME"

# Ctrl+click link rules come only from an untracked rules file (default ~/.config/ide/links.sh, or $IDE_LINK_RULES)
LINK_TEST_DIR="$TEMP_HOME/link-rules-test"
LINK_LOG="$LINK_TEST_DIR/opened.log"
mkdir -p "$LINK_TEST_DIR/bin" "$TEMP_HOME/.config/ide"
cat > "$LINK_TEST_DIR/bin/xdg-open" <<EOF
#!/usr/bin/env bash
printf '%s\n' "\$1" >> "$LINK_LOG"
EOF
chmod +x "$LINK_TEST_DIR/bin/xdg-open"
cat > "$TEMP_HOME/.config/ide/links.sh" <<'EOF'
ide_resolve_link() {
    if [[ "$1" =~ ^tkt/([0-9]+)$ ]]; then
        printf 'https://tickets.example.test/%s\n' "${BASH_REMATCH[1]}"
        return 0
    fi
    return 1
}
EOF
run_link_rules_case() {
    env -u XDG_CONFIG_HOME -u IDE_LINK_RULES -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT HOME="$TEMP_HOME" PATH="$LINK_TEST_DIR/bin:$PATH" DISPLAY=:99 "$@" \
        >/dev/null 2>&1 || true
}
# Default rules location; surrounding punctuation is stripped from the clicked word
run_link_rules_case "$SCRIPT_DIR/bin/ide" _internal open-link "" "(tkt/4242)," "$LINK_TEST_DIR"
# Words the rules decline fall through to local file handling (no such file, so nothing opens)
run_link_rules_case "$SCRIPT_DIR/bin/ide" _internal open-link "" "tkt/draft" "$LINK_TEST_DIR"
# $IDE_LINK_RULES replaces the default location; a missing rules file means no private rules at all
run_link_rules_case env IDE_LINK_RULES="$LINK_TEST_DIR/missing.sh" "$SCRIPT_DIR/bin/ide" _internal open-link "" "tkt/4343" "$LINK_TEST_DIR"
for _ in $(seq 1 40); do
    [ -s "$LINK_LOG" ] && break
    sleep 0.05
done
sleep 0.2
link_log_out="$(cat "$LINK_LOG" 2>/dev/null || true)"
if [ "$link_log_out" = "https://tickets.example.test/4242" ]; then
    pass "bin/ide _internal open-link resolves Ctrl+click words through untracked ide_resolve_link rules (~/.config/ide/links.sh or \$IDE_LINK_RULES) and falls through when they decline"
else
    fail "bin/ide private link rules" "Expected only https://tickets.example.test/4242 to be opened, got: ${link_log_out:-<nothing>}"
fi
rm -rf "$LINK_TEST_DIR" "$TEMP_HOME/.config/ide"

if command -v tmux >/dev/null 2>&1; then
    # Verify tests/test-helper.sh isolates XDG_RUNTIME_DIR and unsets live NVIM_IDE_SOCKET / IDE_* exports so bin/ide and v() never unlink a caller's live nvim-ide-<session>.sock
    HELPER_RT_INIT="$XDG_RUNTIME_DIR"
    FAKE_CALLER_RT="$(mktemp -d /tmp/hs-caller-rt.XXXXXX)"
    RT_GUARD_TMP="$(mktemp -d /tmp/hs-rt-tmux.XXXXXX)"
    RT_GUARD_WS="$TEMP_HOME/ws_rt_guard"
    mkdir -p "$RT_GUARD_WS" "$TEMP_HOME/rt_stubs" "$TEMP_HOME/v_fail_stubs"
    printf '#!/bin/sh\nexec sleep 30\n' > "$TEMP_HOME/rt_stubs/agy"
    chmod +x "$TEMP_HOME/rt_stubs/agy"
    printf '#!/bin/sh\nif [ "$1" = "--headless" ]; then exit 1; fi\nexit 0\n' > "$TEMP_HOME/v_fail_stubs/nvim"
    chmod +x "$TEMP_HOME/v_fail_stubs/nvim"
    python3 -c 'import socket, sys; s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM); s.bind(sys.argv[1]); s.close()' "$FAKE_CALLER_RT/nvim-ide-ws_rt_guard.sock"
    SUB_HELPER_RT="$(
        XDG_RUNTIME_DIR="$FAKE_CALLER_RT" NVIM_IDE_SOCKET="$FAKE_CALLER_RT/nvim-ide-ws_rt_guard.sock" IDE_SESSION="ws_rt_guard" IDE_WORKDIR="$RT_GUARD_WS" IDE_INITIAL_ROOT="$RT_GUARD_WS" TMUX_TMPDIR="$RT_GUARD_TMP" PATH="$TEMP_HOME/rt_stubs:$PATH" SHELL="/bin/bash" bash -c '
            set -euo pipefail
            . "$1/tests/test-helper.sh"
            printf "%s|%s|%s\n" "$XDG_RUNTIME_DIR" "${NVIM_IDE_SOCKET:-}" "${IDE_SESSION:-}"
            "$1/bin/ide" --2pane --detach "$2" >/dev/null 2>&1
            "$1/bin/ide" quit --force ws_rt_guard >/dev/null 2>&1
            TMUX="" TMUX_PANE="" tmux -S "$TMUX_TMPDIR/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
            if command -v zsh >/dev/null 2>&1; then
                PATH="$3:$PATH" zsh -c '\''source "$1/dotfiles/.zsh-functions"; v -R /dev/null'\'' _ "$1" >/dev/null 2>&1 || true
            fi
        ' _ "$SCRIPT_DIR" "$RT_GUARD_WS" "$TEMP_HOME/v_fail_stubs"
    )" || true
    SUB_RT_DIR="${SUB_HELPER_RT%%|*}"
    SUB_RT_REST="${SUB_HELPER_RT#*|}"
    TMUX="" TMUX_PANE="" tmux -S "$RT_GUARD_TMP/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
    if [ -d "$HELPER_RT_INIT" ] && [ "$HELPER_RT_INIT" = "$_HS_TEST_RUNTIME_DIR" ] && \
       [ "$HELPER_RT_INIT" != "/tmp" ] && [ "$HELPER_RT_INIT" != "/run/user/$(id -u)" ] && \
       [ -n "$SUB_RT_DIR" ] && [ "$SUB_RT_DIR" != "$FAKE_CALLER_RT" ] && [ ! -e "$SUB_RT_DIR" ] && \
       [ "$SUB_RT_REST" = "|" ] && \
       [ -S "$FAKE_CALLER_RT/nvim-ide-ws_rt_guard.sock" ]; then
        pass "tests/test-helper.sh isolates XDG_RUNTIME_DIR and clears live NVIM_IDE_SOCKET/IDE_* exports so bin/ide and v() never unlink live caller nvim-ide-<session>.sock sockets"
    else
        fail "tests/test-helper.sh XDG_RUNTIME_DIR & NVIM_IDE_SOCKET isolation" "init='$HELPER_RT_INIT' sub='$SUB_HELPER_RT' caller_sock_alive=$([ -S "$FAKE_CALLER_RT/nvim-ide-ws_rt_guard.sock" ] && echo 1 || echo 0)"
    fi
    rm -rf "$FAKE_CALLER_RT" "$RT_GUARD_TMP" "$RT_GUARD_WS" "$TEMP_HOME/rt_stubs" "$TEMP_HOME/v_fail_stubs"

    QUIT_TMPDIR="$(mktemp -d)"
    MOUSE_TMPDIR="$(mktemp -d)"
    export TMUX_TMPDIR="$TMUX_TEST_TMPDIR"
    export XDG_RUNTIME_DIR="$TMUX_TEST_TMPDIR"
    export IDE_LINK_RULES="$TEMP_HOME/no-host-rules.sh"
    unset TMUX TMUX_PANE

    IDE_AI_STUB_DIR="$TEMP_HOME/ai_stubs"
    mkdir -p "$IDE_AI_STUB_DIR"
    for ai_stub in agy claude codex; do
        printf '#!/bin/sh\nexec sleep 300\n' > "$IDE_AI_STUB_DIR/$ai_stub"
        chmod +x "$IDE_AI_STUB_DIR/$ai_stub"
    done
    OLD_TMUX_PATH="$PATH"
    OLD_TMUX_SHELL="${SHELL:-}"
    OLD_HAS_NVIM_TS_SKIP="${NVIM_TS_SKIP_AUTO_INSTALL+set}"
    OLD_NVIM_TS_SKIP="${NVIM_TS_SKIP_AUTO_INSTALL:-}"
    export PATH="$IDE_AI_STUB_DIR:$PATH"
    export SHELL="/bin/bash"
    export NVIM_TS_SKIP_AUTO_INSTALL=1

    MAIN_WS_OUT="$TEMP_HOME/main_ws_results.txt"
    QUIT_WS_OUT="$TEMP_HOME/quit_ws_results.txt"
    MOUSE_WS_OUT="$TEMP_HOME/mouse_ws_results.txt"

    # Sub-suite A: 2-pane, ide_session_name, and 3-pane workspace lifecycle (on $TMUX_TEST_TMPDIR)
    (
        IDE_WS_2P="$TEMP_HOME/ws_2pane_test"
        IDE_WS_3P="$TEMP_HOME/ws_3pane_test"
        mkdir -p "$IDE_WS_2P" "$IDE_WS_3P"

        env -u IDE_AI_CLI "$SCRIPT_DIR/bin/ide" --2pane --detach "$IDE_WS_2P"
        if tmux has-session -t "=ws_2pane_test" 2>/dev/null; then
            pane_cnt="$(tmux list-panes -t "=ws_2pane_test:" | wc -l | tr -d ' ')"
            win_cnt="$(tmux list-windows -t "=ws_2pane_test" | wc -l | tr -d ' ')"
            env_out="$(tmux show-environment -t "=ws_2pane_test" 2>/dev/null || true)"
            if [ "$pane_cnt" = "2" ] && [ "$win_cnt" = "1" ] && grep -q "NVIM_IDE_SOCKET=" <<< "$env_out" && grep -q "NVIM_IDE_PANE=" <<< "$env_out" && grep -q "IDE_AI_PANE=" <<< "$env_out" && grep -q "IDE_AI_CLI=agy" <<< "$env_out" && grep -q "FORCE_HYPERLINK=1" <<< "$env_out"; then
                echo "PASS:bin/ide --2pane layout spawns 2 side-by-side panes (50% AI | 50% Editor) in a single window and exports NVIM_IDE_SOCKET, NVIM_IDE_PANE, IDE_AI_PANE, IDE_AI_CLI=agy, and FORCE_HYPERLINK=1"
            else
                echo "FAIL:bin/ide 2-pane layout:Expected 2 panes in 1 window and NVIM_IDE_* / IDE_AI_PANE / IDE_AI_CLI=agy / FORCE_HYPERLINK=1 env vars, got panes=$pane_cnt wins=$win_cnt env=$env_out"
            fi
            "$SCRIPT_DIR/bin/ide" quit --force "ws_2pane_test" >/dev/null 2>&1
        else
            echo "FAIL:bin/ide 2-pane creation:Session ws_2pane_test was not created"
        fi

        # Verify custom session naming via ide_session_name in $IDE_LINK_RULES
        CUSTOM_RULES_FILE="$TEMP_HOME/custom_session_rules.sh"
        CUSTOM_CLIENT_DIR="$TEMP_HOME/cloud_clients/feature_alpha/monorepo_root"
        mkdir -p "$CUSTOM_CLIENT_DIR"
        cat > "$CUSTOM_RULES_FILE" <<'SH'
ide_session_name() {
    local dir="$1"
    if [[ "$dir" == */cloud_clients/*/* ]]; then
        local rem="${dir#*/cloud_clients/}"
        printf '%s\n' "${rem%%/*}"
        return 0
    fi
    return 1
}
SH
        IDE_LINK_RULES="$CUSTOM_RULES_FILE" "$SCRIPT_DIR/bin/ide" --2pane --detach "$CUSTOM_CLIENT_DIR"
        if tmux has-session -t "=feature_alpha" 2>/dev/null; then
            echo "PASS:bin/ide derives custom tmux session name via ide_session_name in \$IDE_LINK_RULES"
            "$SCRIPT_DIR/bin/ide" quit --force "feature_alpha" >/dev/null 2>&1
        else
            echo "FAIL:bin/ide ide_session_name hook:Expected session 'feature_alpha' to be created for $CUSTOM_CLIENT_DIR"
        fi
        rm -rf "$CUSTOM_RULES_FILE" "$TEMP_HOME/cloud_clients"

        # Verify external workspace resolution (ide_resolve_workspace + $IDE_WORKSPACE_DIRS), zero-I/O active-session reattach,
        # strict rejection of nonexistent subpath typos, literal CWD preservation for bare ide / . / ./sub, and bounded non-Git file scanning
        EXT_WS_TMP="$TEMP_HOME/ext_ws_suite"
        EXT_HOOK_LOG="$EXT_WS_TMP/hook_calls.log"
        EXT_RULES="$EXT_WS_TMP/rules.sh"
        mkdir -p "$EXT_WS_TMP/mounts/ws_alpha/src_root/pkg/api" "$EXT_WS_TMP/mounts/ws_alpha/local_sub" "$EXT_WS_TMP/mounts/ws_beta/app" "$EXT_WS_TMP/caller_cwd"
        cat > "$EXT_RULES" <<SH
ide_session_name() {
    local d="\$1"
    if [[ "\$d" == "$EXT_WS_TMP/mounts/"* ]]; then
        local rem="\${d#"$EXT_WS_TMP/mounts/"}"
        printf '%s\n' "\${rem%%/*}"
        return 0
    fi
    return 1
}
ide_resolve_workspace() {
    printf 'resolve:%s\n' "\$1" >> "$EXT_HOOK_LOG"
    local t="\${1%/}"
    if [[ "\$t" == "$EXT_WS_TMP/mounts/ws_alpha" ]]; then
        printf '%s\n' "$EXT_WS_TMP/mounts/ws_alpha/src_root"
        return 0
    fi
    if [[ "\$t" == "ws_alpha" ]]; then
        printf '%s\n' "$EXT_WS_TMP/mounts/ws_alpha/src_root"
        return 0
    fi
    if [[ "\$t" == ws_alpha/* ]]; then
        local sub="\${t#ws_alpha/}"
        [[ -d "$EXT_WS_TMP/mounts/ws_alpha/src_root/\$sub" ]] || return 1
        printf '%s\n' "$EXT_WS_TMP/mounts/ws_alpha/src_root/\$sub"
        return 0
    fi
    return 1
}
ide_resolve_link() {
    if [[ "\$1" == "//pkg/api:handler" ]]; then
        printf 'file://%s/inner/target_leaf.txt#L2\n' "\$2"
        return 0
    fi
    return 1
}
SH
        (cd "$EXT_WS_TMP/caller_cwd" && IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" --2pane --detach ws_alpha)
        wdir_alpha="$(tmux show-options -qv -t "=ws_alpha:" @ide_workdir 2>/dev/null || true)"
        rm -f "$EXT_HOOK_LOG"
        # Active IDE session reattach by single-token name must NOT invoke ide_resolve_workspace
        (cd "$EXT_WS_TMP/caller_cwd" && IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" --agent claude --detach ws_alpha)
        ai_after_reattach="$(tmux show-options -qv -t "=ws_alpha:" @ide_ai_cli 2>/dev/null || true)"
        reattach_hook_hits="0"
        if [ -s "$EXT_HOOK_LOG" ]; then
            reattach_hook_hits="1"
        fi
        "$SCRIPT_DIR/bin/ide" quit --force ws_alpha >/dev/null 2>&1 || true

        # Plain non-IDE tmux session with matching name must NOT be hijacked as an IDE session
        tmux new-session -d -s plain_only -x 120 -y 40 "exec sleep 300"
        plain_hijacked="0"
        if (cd "$EXT_WS_TMP/caller_cwd" && IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" --2pane --detach plain_only >/dev/null 2>&1); then
            plain_hijacked="1"
        fi
        tmux kill-session -t "=plain_only" >/dev/null 2>&1 || true

        # Shorthand subpath resolution vs nonexistent subpath typo rejection
        (cd "$EXT_WS_TMP/caller_cwd" && IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" --2pane --detach ws_alpha/pkg/api)
        wdir_alpha_sub="$(tmux show-options -qv -t "=ws_alpha:" @ide_workdir 2>/dev/null || true)"
        "$SCRIPT_DIR/bin/ide" quit --force ws_alpha >/dev/null 2>&1 || true
        typo_rejected="1"
        if (cd "$EXT_WS_TMP/caller_cwd" && IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" --2pane --detach ws_alpha/typo_missing >/dev/null 2>&1); then
            typo_rejected="0"
        fi

        # Bare ide, ide ., and ide ./local_sub must stay strictly literal even inside a workspace mount root
        rm -f "$EXT_HOOK_LOG"
        (cd "$EXT_WS_TMP/mounts/ws_alpha" && IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" --2pane --detach)
        wdir_bare="$(tmux show-options -qv -t "=ws_alpha:" @ide_workdir 2>/dev/null || true)"
        "$SCRIPT_DIR/bin/ide" quit --force ws_alpha >/dev/null 2>&1 || true
        (cd "$EXT_WS_TMP/mounts/ws_alpha" && IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" --2pane --detach .)
        wdir_dot="$(tmux show-options -qv -t "=ws_alpha:" @ide_workdir 2>/dev/null || true)"
        "$SCRIPT_DIR/bin/ide" quit --force ws_alpha >/dev/null 2>&1 || true
        (cd "$EXT_WS_TMP/mounts/ws_alpha" && IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" --2pane --detach ./local_sub)
        wdir_dotsub="$(tmux show-options -qv -t "=ws_alpha:" @ide_workdir 2>/dev/null || true)"
        "$SCRIPT_DIR/bin/ide" quit --force ws_alpha >/dev/null 2>&1 || true
        literal_hook_hits="0"
        if [ -s "$EXT_HOOK_LOG" ]; then
            literal_hook_hits="1"
        fi

        # IDE_WORKSPACE_DIRS colon-separated fallback without links.sh, AND ide_workspace_dirs fallback when links.sh mentions ide_resolve_workspace in comments/partial rules
        (cd "$EXT_WS_TMP/caller_cwd" && IDE_LINK_RULES="$EXT_WS_TMP/none.sh" IDE_WORKSPACE_DIRS="$EXT_WS_TMP/mounts/ws_beta" "$SCRIPT_DIR/bin/ide" --2pane --detach ws_beta/app)
        wdir_env_beta="$(tmux show-options -qv -t "=app:" @ide_workdir 2>/dev/null || true)"
        env_typo_rejected="1"
        if (cd "$EXT_WS_TMP/caller_cwd" && IDE_LINK_RULES="$EXT_WS_TMP/none.sh" IDE_WORKSPACE_DIRS="$EXT_WS_TMP/mounts/ws_beta" "$SCRIPT_DIR/bin/ide" --2pane --detach ws_beta/missing >/dev/null 2>&1); then
            env_typo_rejected="0"
        fi
        COMMENT_RULES="$EXT_WS_TMP/comment_rules.sh"
        mkdir -p "$EXT_WS_TMP/mounts/ws_commented"
        cat > "$COMMENT_RULES" <<SH
# Optional hook: ide_resolve_workspace TARGET
ide_workspace_dirs() {
    printf '%s\n' "$EXT_WS_TMP/mounts/ws_commented"
}
SH
        (cd "$EXT_WS_TMP/caller_cwd" && IDE_LINK_RULES="$COMMENT_RULES" "$SCRIPT_DIR/bin/ide" --2pane --detach ws_commented)
        wdir_commented="$(tmux show-options -qv -t "=ws_commented:" @ide_workdir 2>/dev/null || true)"
        "$SCRIPT_DIR/bin/ide" quit --force ws_commented >/dev/null 2>&1 || true
        exp_src_root="$(cd "$EXT_WS_TMP/mounts/ws_alpha/src_root" && pwd -P)"
        exp_sub_api="$(cd "$EXT_WS_TMP/mounts/ws_alpha/src_root/pkg/api" && pwd -P)"
        exp_raw_alpha="$(cd "$EXT_WS_TMP/mounts/ws_alpha" && pwd -P)"
        exp_local_sub="$(cd "$EXT_WS_TMP/mounts/ws_alpha/local_sub" && pwd -P)"
        exp_beta_app="$(cd "$EXT_WS_TMP/mounts/ws_beta/app" && pwd -P)"
        exp_commented="$(cd "$EXT_WS_TMP/mounts/ws_commented" && pwd -P)"
        if [ "$wdir_alpha" = "$exp_src_root" ] && [ "$ai_after_reattach" = "claude" ] && [ "$reattach_hook_hits" = "0" ] && \
           [ "$plain_hijacked" = "0" ] && [ "$wdir_alpha_sub" = "$exp_sub_api" ] && [ "$typo_rejected" = "1" ] && \
           [ "$wdir_bare" = "$exp_raw_alpha" ] && [ "$wdir_dot" = "$exp_raw_alpha" ] && [ "$wdir_dotsub" = "$exp_local_sub" ] && \
           [ "$literal_hook_hits" = "0" ] && [ "$wdir_env_beta" = "$exp_beta_app" ] && [ "$env_typo_rejected" = "1" ] && \
           [ "$wdir_commented" = "$exp_commented" ]; then
            echo "PASS:bin/ide resolves external workspaces via ide_resolve_workspace, ide_workspace_dirs, and \$IDE_WORKSPACE_DIRS, reattaches active IDE sessions with zero hook I/O, rejects subpath typos, and keeps bare/./relative launches literal"
        else
            echo "FAIL:bin/ide external workspace resolution:alpha=$wdir_alpha ai=$ai_after_reattach rhits=$reattach_hook_hits plain=$plain_hijacked sub=$wdir_alpha_sub typo=$typo_rejected bare=$wdir_bare dot=$wdir_dot dotsub=$wdir_dotsub lhits=$literal_hook_hits beta=$wdir_env_beta etypo=$env_typo_rejected comm=$wdir_commented"
        fi

        # Verify bounded resolve_workspace_file() & open_in_editor(): zero git forks in non-Git mounts, <=128 entry/dir & <=128 dir walk cap, and ide_resolve_link priority
        WIDE_DIR="$EXT_WS_TMP/wide_non_git"
        GIT_SPY_DIR="$EXT_WS_TMP/git_spy"
        GIT_SPY_LOG="$EXT_WS_TMP/git_spy.log"
        mkdir -p "$WIDE_DIR" "$GIT_SPY_DIR"
        REAL_GIT_BIN="$(command -v git || true)"
        cat > "$GIT_SPY_DIR/git" <<SH
#!/usr/bin/env bash
printf '%s\n' "\$*" >> "$GIT_SPY_LOG"
exec "${REAL_GIT_BIN:-/bin/false}" "\$@"
SH
        chmod +x "$GIT_SPY_DIR/git"
        python3 - "$WIDE_DIR" <<'PY'
import os, sys
wide = sys.argv[1]
for idx in range(150):
    os.makedirs(os.path.join(wide, f"top_{idx:03d}"), exist_ok=True)
sub = os.path.join(wide, "top_005", "work", "inner")
os.makedirs(sub, exist_ok=True)
with open(os.path.join(sub, "target_leaf.txt"), "w", encoding="utf-8") as fh:
    fh.write("line1\nline2\nline3\n")
deep = os.path.join(wide, "deep_grid")
for idx in range(40):
    for jdx in range(10):
        os.makedirs(os.path.join(deep, f"a_{idx:02d}", f"b_{jdx:02d}"), exist_ok=True)
PY
        tmux set-option -q -t "=app:" @ide_initial_root "$WIDE_DIR"
        tmux set-option -q -t "=app:" @ide_workdir "$WIDE_DIR/top_005/work"
        sock_app="$(tmux show-options -qv -t "=app:" @ide_socket 2>/dev/null || true)"
        app_nvim_pid=""
        if command -v nvim >/dev/null 2>&1 && [ -n "$sock_app" ]; then
            if ! wait_for_nvim_socket "$sock_app" 20 1; then
                nvim --clean --headless --listen "$sock_app" </dev/null >/dev/null 2>&1 &
                app_nvim_pid=$!
                wait_for_nvim_socket "$sock_app" 30 1 || true
            fi
        fi
        rm -f "$GIT_SPY_LOG"
        (cd "$WIDE_DIR/top_005/work" && PATH="$GIT_SPY_DIR:$PATH" IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" open "//pkg/api:handler" app >/dev/null 2>&1 || true)
        opened_custom=""
        line_custom=""
        if command -v nvim >/dev/null 2>&1 && [ -n "$sock_app" ] && [ -S "$sock_app" ]; then
            opened_custom="$(NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$sock_app" --remote-expr "expand('%:p')" </dev/null 2>/dev/null || true)"
            line_custom="$(NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$sock_app" --remote-expr "line('.')" </dev/null 2>/dev/null | tr -cd '0-9' || true)"
            NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$sock_app" --remote-send "<C-\\><C-n><Cmd>enew!<CR>" </dev/null >/dev/null 2>&1 || true
        fi
        (cd "$WIDE_DIR/top_005/work" && PATH="$GIT_SPY_DIR:$PATH" IDE_LINK_RULES="$EXT_RULES" "$SCRIPT_DIR/bin/ide" open "target_leaf.txt:3" app >/dev/null 2>&1 || true)
        opened_scan=""
        line_scan=""
        if command -v nvim >/dev/null 2>&1 && [ -n "$sock_app" ] && [ -S "$sock_app" ]; then
            opened_scan="$(NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$sock_app" --remote-expr "expand('%:p')" </dev/null 2>/dev/null || true)"
            line_scan="$(NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$sock_app" --remote-expr "line('.')" </dev/null 2>/dev/null | tr -cd '0-9' || true)"
        fi
        git_forks_non_git="0"
        if [ -s "$GIT_SPY_LOG" ]; then
            git_forks_non_git="1"
        fi
        if [ -n "$app_nvim_pid" ]; then
            kill "$app_nvim_pid" >/dev/null 2>&1 || true
        fi
        "$SCRIPT_DIR/bin/ide" quit --force app >/dev/null 2>&1 || true

        # Verify 128-entry per-dir cap and 128-dir walk cap via Go unit test in internal/links
        scandir_cap_ok="0"
        if (cd "$SCRIPT_DIR" && go test -count=1 -run TestResolveWorkspaceFileScandirCap ./internal/links >/dev/null 2>&1); then
            scandir_cap_ok="1"
        fi
        exp_leaf="$(cd "$WIDE_DIR/top_005/work/inner" && pwd -P)/target_leaf.txt"
        if [ "$git_forks_non_git" = "0" ] && [ "$scandir_cap_ok" = "1" ] && \
           { ! command -v nvim >/dev/null 2>&1 || { [ "$opened_custom" = "$exp_leaf" ] && [ "$line_custom" = "2" ] && [ "$opened_scan" = "$exp_leaf" ] && [ "$line_scan" = "3" ]; }; }; then
            echo "PASS:bin/ide open_in_editor and resolve_workspace_file resolve ide_resolve_link before wildcard scanning, fork zero git subprocesses in non-Git mounts, and cap os.scandir walks at <= 128 entries/dirs"
        else
            echo "FAIL:bin/ide bounded non-Git file resolution:git_forks=$git_forks_non_git cap=$scandir_cap_ok custom=$opened_custom:$line_custom scan=$opened_scan:$line_scan exp=$exp_leaf"
        fi
        rm -rf "$EXT_WS_TMP"

        "$SCRIPT_DIR/bin/ide" --agent claude --detach "$IDE_WS_3P"
        if tmux has-session -t "=ws_3pane_test" 2>/dev/null; then
            pane_cnt_3="$(tmux list-panes -t "=ws_3pane_test:" | wc -l | tr -d ' ')"
            win_cnt_3="$(tmux list-windows -t "=ws_3pane_test" | wc -l | tr -d ' ')"
            env_out_3="$(tmux show-environment -t "=ws_3pane_test" 2>/dev/null || true)"
            ed_pane="$(tmux show-options -qv -t "=ws_3pane_test:" @ide_editor_pane)"
            ai_pane="$(tmux show-options -qv -t "=ws_3pane_test:" @ide_ai_pane)"
            term_pane="$(tmux show-options -qv -t "=ws_3pane_test:" @ide_term_pane)"
            main_win="$(tmux show-options -qv -t "=ws_3pane_test:" @ide_main_win)"
            initial_active="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            win_width="$(tmux display-message -p -t "$main_win" "#{window_width}")"
            term_width="$(tmux display-message -p -t "$term_pane" "#{pane_width}")"
            if [ "$pane_cnt_3" = "3" ] && [ "$win_cnt_3" = "1" ] && [ "$initial_active" = "$ai_pane" ] && [ "$term_width" = "$win_width" ] && grep -q "IDE_TERM_PANE=" <<< "$env_out_3" && grep -q "IDE_AI_PANE=" <<< "$env_out_3" && grep -q "IDE_AI_CLI=claude" <<< "$env_out_3" && grep -q "FORCE_HYPERLINK=1" <<< "$env_out_3" && ! grep -q "IDE_TREE_PANE=" <<< "$env_out_3"; then
                echo "PASS:bin/ide default 3-pane layout spawns all 3 panes (Top-Left 50%x75% AI Agent, Top-Right 50%x75% Editor, Bottom 100%x25% Full-Width Shell) in a single window with initial focus on AI"
            else
                echo "FAIL:bin/ide 3-pane layout:Expected 3 panes in 1 window, initial_active=$ai_pane (got $initial_active), term_width=$win_width (got $term_width), IDE_TERM_PANE, IDE_AI_PANE, and IDE_AI_CLI=claude, got panes=$pane_cnt_3 wins=$win_cnt_3 env=$env_out_3"
            fi

            # Simulate outer client attach-session clearing session env vars
            tmux set-environment -t "=ws_3pane_test" -r NVIM_IDE_PANE

            # Test focus toggles (_internal toggle, _internal show term/editor), bounce-back, and zoom preservation
            "$SCRIPT_DIR/bin/ide" _internal toggle "ws_3pane_test"
            active_after_t1="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            pane_cnt_after_t1="$(tmux list-panes -t "$main_win" | wc -l | tr -d ' ')"

            "$SCRIPT_DIR/bin/ide" _internal toggle "ws_3pane_test"
            active_after_t2="$(tmux display-message -p -t "$main_win" "#{pane_id}")"

            "$SCRIPT_DIR/bin/ide" _internal show term "ws_3pane_test"
            active_after_term1="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            "$SCRIPT_DIR/bin/ide" _internal show term "ws_3pane_test"
            active_after_term2="$(tmux display-message -p -t "$main_win" "#{pane_id}")"

            "$SCRIPT_DIR/bin/ide" _internal show editor "ws_3pane_test"
            active_after_ed1="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            "$SCRIPT_DIR/bin/ide" _internal show editor "ws_3pane_test"
            active_after_ed2="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            zoom_no_ed="$(tmux display-message -p -t "$main_win" "#{window_zoomed_flag}")"

            "$SCRIPT_DIR/bin/ide" _internal show editor "ws_3pane_test"
            tmux resize-pane -Z -t "$ed_pane"
            zoom_in_ed="$(tmux display-message -p -t "$main_win" "#{window_zoomed_flag}")"
            "$SCRIPT_DIR/bin/ide" _internal toggle "ws_3pane_test"
            active_zoom_ai="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            zoom_in_ai="$(tmux display-message -p -t "$main_win" "#{window_zoomed_flag}")"
            "$SCRIPT_DIR/bin/ide" _internal show editor "ws_3pane_test"
            active_zoom_ed="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            zoom_back_ed="$(tmux display-message -p -t "$main_win" "#{window_zoomed_flag}")"
            tmux resize-pane -Z -t "$ed_pane"
            zoom_after_unzoom="$(tmux display-message -p -t "$main_win" "#{window_zoomed_flag}")"

            if [ "$pane_cnt_after_t1" = "3" ] && \
               [ "$active_after_t1" = "$ed_pane" ] && \
               [ "$active_after_t2" = "$ai_pane" ] && \
               [ "$active_after_term1" = "$term_pane" ] && \
               [ "$active_after_term2" = "$ai_pane" ] && \
               [ "$active_after_ed1" = "$ed_pane" ] && \
               [ "$active_after_ed2" = "$ai_pane" ] && \
               [ "$zoom_no_ed" = "0" ] && \
               [ "$zoom_in_ed" = "1" ] && \
               [ "$active_zoom_ai" = "$ai_pane" ] && [ "$zoom_in_ai" = "1" ] && \
               [ "$active_zoom_ed" = "$ed_pane" ] && [ "$zoom_back_ed" = "1" ] && \
               [ "$zoom_after_unzoom" = "0" ]; then
                echo "PASS:bin/ide _internal toggle and show focus and bounce back across AI, Editor, and Shell panes while preserving zoom state"
            else
                echo "FAIL:bin/ide focus/zoom toggles:Unexpected focus/zoom state: t1=$active_after_t1(exp $ed_pane) t2=$active_after_t2(exp $ai_pane) term1=$active_after_term1(exp $term_pane) term2=$active_after_term2(exp $ai_pane) ed1=$active_after_ed1 ed2=$active_after_ed2 z_no=$zoom_no_ed z_ed=$zoom_in_ed z_ai=$zoom_in_ai($active_zoom_ai) z_back=$zoom_back_ed($active_zoom_ed) unzoom=$zoom_after_unzoom"
            fi

            # Test non-destructive pane parking/unparking (_internal park term/editor/ai) and last-pane guard
            ed_pid_0="$(tmux display-message -p -t "$ed_pane" "#{pane_pid}")"
            term_pid_0="$(tmux display-message -p -t "$term_pane" "#{pane_pid}")"
            ai_pid_0="$(tmux display-message -p -t "$ai_pane" "#{pane_pid}")"
            term_h_0="$(tmux display-message -p -t "$term_pane" "#{pane_height}")"
            main_allow_rename="$(tmux show-options -wqv -t "$main_win" allow-rename 2>/dev/null || true)"
            "$SCRIPT_DIR/bin/ide" _internal park term "ws_3pane_test"
            panes_after_park_term="$(tmux list-panes -t "$main_win" | wc -l | tr -d ' ')"
            park_term_win="$(tmux display-message -p -t "$term_pane" "#{window_name}" 2>/dev/null || true)"
            term_parked_flag1="$(tmux show-options -qv -t "=ws_3pane_test:" @ide_term_parked 2>/dev/null || true)"
            "$SCRIPT_DIR/bin/ide" _internal park editor "ws_3pane_test"
            panes_after_park_ed="$(tmux list-panes -t "$main_win" | wc -l | tr -d ' ')"
            park_ed_win="$(tmux display-message -p -t "$ed_pane" "#{window_name}" 2>/dev/null || true)"
            ed_parked_flag1="$(tmux show-options -qv -t "=ws_3pane_test:" @ide_ed_parked 2>/dev/null || true)"
            # Refuses to hide the last visible pane (AI)
            "$SCRIPT_DIR/bin/ide" _internal park ai "ws_3pane_test"
            panes_after_last_guard="$(tmux list-panes -t "$main_win" | wc -l | tr -d ' ')"
            # _internal status-click on the Editor badge unparks Editor and focuses it; _internal park term unparks Shell at the bottom full-width
            "$SCRIPT_DIR/bin/ide" _internal status-click "45" "ws_3pane_test"
            active_after_unpark_ed="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            ed_parked_flag0="$(tmux show-options -qv -t "=ws_3pane_test:" @ide_ed_parked 2>/dev/null || true)"
            # Verify _internal status-click caps status-left width at 48 for session names > 42 chars
            long_sess="ws_3pane_test_very_long_session_name_exceeding_48_chars"
            tmux rename-session -t "=ws_3pane_test" "$long_sess"
            "$SCRIPT_DIR/bin/ide" _internal status-click "52" "$long_sess"
            active_after_long_click="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            tmux rename-session -t "=$long_sess" "ws_3pane_test"
            "$SCRIPT_DIR/bin/ide" _internal park term "ws_3pane_test"
            term_parked_flag0="$(tmux show-options -qv -t "=ws_3pane_test:" @ide_term_parked 2>/dev/null || true)"
            panes_after_unpark_all="$(tmux list-panes -t "$main_win" | wc -l | tr -d ' ')"
            term_w_restored="$(tmux display-message -p -t "$term_pane" "#{pane_width}")"
            term_h_restored="$(tmux display-message -p -t "$term_pane" "#{pane_height}")"
            ed_pid_1="$(tmux display-message -p -t "$ed_pane" "#{pane_pid}")"
            term_pid_1="$(tmux display-message -p -t "$term_pane" "#{pane_pid}")"
            ai_pid_1="$(tmux display-message -p -t "$ai_pane" "#{pane_pid}")"
            if [ "$main_allow_rename" = "off" ] && \
               [ "$panes_after_park_term" = "2" ] && [ "$park_term_win" = "_ide_park_term" ] && [ "$term_parked_flag1" = "1" ] && \
               [ "$panes_after_park_ed" = "1" ] && [ "$park_ed_win" = "_ide_park_editor" ] && [ "$ed_parked_flag1" = "1" ] && \
               [ "$panes_after_last_guard" = "1" ] && [ "$active_after_unpark_ed" = "$ed_pane" ] && [ "$ed_parked_flag0" = "0" ] && \
               [ "$active_after_long_click" = "$ai_pane" ] && \
               [ "$panes_after_unpark_all" = "3" ] && [ "$term_parked_flag0" = "0" ] && [ "$term_w_restored" = "$win_width" ] && [ "$term_h_restored" = "$term_h_0" ] && \
               [ "$ed_pid_0" = "$ed_pid_1" ] && [ "$term_pid_0" = "$term_pid_1" ] && [ "$ai_pid_0" = "$ai_pid_1" ]; then
                echo "PASS:bin/ide _internal park and status-click non-destructively park/unpark panes via _ide_park_<role>, track @ide_*_parked, lock main_win rename, guard the last visible pane, and restore geometry and PIDs"
            else
                echo "FAIL:bin/ide pane parking/unparking:Unexpected state: main_rename=$main_allow_rename park_term=$panes_after_park_term($park_term_win,flag=$term_parked_flag1->$term_parked_flag0) park_ed=$panes_after_park_ed($park_ed_win,flag=$ed_parked_flag1->$ed_parked_flag0) guard=$panes_after_last_guard unpark_ed=$active_after_unpark_ed long_click=$active_after_long_click all=$panes_after_unpark_all w=$term_w_restored/$win_width h=$term_h_restored/$term_h_0 pids=$ed_pid_0/$ed_pid_1,$term_pid_0/$term_pid_1,$ai_pid_0/$ai_pid_1"
            fi

            # Test directional pane swapping (_internal swap right|left|down|up) including horizontal wrap,
            # plus parking/unparking both top panes while vertically swapped (`_internal swap down`)
            tmux select-pane -t "$ai_pane"
            "$SCRIPT_DIR/bin/ide" _internal swap right "ws_3pane_test"
            ed_left_swap1="$(tmux display-message -p -t "$ed_pane" "#{pane_left}")"
            ai_left_swap1="$(tmux display-message -p -t "$ai_pane" "#{pane_left}")"
            swapped_flag1="$(tmux show-options -qv -t "ws_3pane_test" @ide_swapped 2>/dev/null || true)"
            "$SCRIPT_DIR/bin/ide" _internal swap right "ws_3pane_test"
            ed_left_swap2="$(tmux display-message -p -t "$ed_pane" "#{pane_left}")"
            ai_left_swap2="$(tmux display-message -p -t "$ai_pane" "#{pane_left}")"
            "$SCRIPT_DIR/bin/ide" _internal swap down "ws_3pane_test"
            ai_top_down="$(tmux display-message -p -t "$ai_pane" "#{pane_top}")"
            term_top_down="$(tmux display-message -p -t "$term_pane" "#{pane_top}")"
            "$SCRIPT_DIR/bin/ide" _internal park term "ws_3pane_test"
            park_allow_rename="$(tmux show-options -wqv -t "$term_pane" allow-rename 2>/dev/null || true)"
            "$SCRIPT_DIR/bin/ide" _internal park editor "ws_3pane_test"
            "$SCRIPT_DIR/bin/ide" _internal park editor "ws_3pane_test"
            "$SCRIPT_DIR/bin/ide" _internal park term "ws_3pane_test"
            term_top_restored="$(tmux display-message -p -t "$term_pane" "#{pane_top}")"
            ed_top_restored="$(tmux display-message -p -t "$ed_pane" "#{pane_top}")"
            ai_top_restored="$(tmux display-message -p -t "$ai_pane" "#{pane_top}")"
            ai_w_restored="$(tmux display-message -p -t "$ai_pane" "#{pane_width}")"
            tmux select-pane -t "$ai_pane"
            "$SCRIPT_DIR/bin/ide" _internal swap up "ws_3pane_test"
            ai_top_up="$(tmux display-message -p -t "$ai_pane" "#{pane_top}")"
            term_top_up="$(tmux display-message -p -t "$term_pane" "#{pane_top}")"
            if [ "$ed_left_swap1" = "0" ] && [ "${ai_left_swap1:-0}" -gt 0 ] && [ "$swapped_flag1" = "1" ] && \
               [ "$ai_left_swap2" = "0" ] && [ "${ed_left_swap2:-0}" -gt 0 ] && \
               [ "${ai_top_down:-0}" -gt 0 ] && [ "$term_top_down" = "0" ] && \
               [ "$park_allow_rename" = "off" ] && \
               [ "$term_top_restored" = "0" ] && [ "$ed_top_restored" = "0" ] && \
               [ "${ai_top_restored:-0}" -gt 0 ] && [ "$ai_w_restored" = "$win_width" ] && \
               [ "$ai_top_up" = "0" ] && [ "${term_top_up:-0}" -gt 0 ]; then
                echo "PASS:bin/ide _internal swap right/left/down/up directionally swaps panes, wraps horizontally across the top split, and preserves vertically-swapped layouts across multi-pane parking/unparking"
            else
                echo "FAIL:bin/ide _internal swap:Unexpected swap coordinates: swap1(ed=$ed_left_swap1,ai=$ai_left_swap1,flag=$swapped_flag1) swap2(ed=$ed_left_swap2,ai=$ai_left_swap2) down(ai_top=$ai_top_down,term_top=$term_top_down) restored(term_top=$term_top_restored,ed_top=$ed_top_restored,ai_top=$ai_top_restored,ai_w=$ai_w_restored/$win_width,rename=$park_allow_rename) up(ai_top=$ai_top_up,term_top=$term_top_up)"
            fi

            "$SCRIPT_DIR/bin/ide" --agent codex --detach "$IDE_WS_3P"
            env_out_codex="$(tmux show-environment -t "ws_3pane_test" 2>/dev/null || true)"
            "$SCRIPT_DIR/bin/ide" --agent openai --detach "$IDE_WS_3P"
            env_out_openai="$(tmux show-environment -t "ws_3pane_test" 2>/dev/null || true)"
            IDE_AI_CLI="agy" "$SCRIPT_DIR/bin/ide" --detach "$IDE_WS_3P"
            env_out_reattach="$(tmux show-environment -t "ws_3pane_test" 2>/dev/null || true)"
            opt_out_reattach="$(tmux show-options -qv -t "ws_3pane_test" @ide_ai_cli 2>/dev/null || true)"
            if grep -q "IDE_AI_CLI=codex" <<< "$env_out_codex" && \
               grep -q "IDE_AI_CLI=codex" <<< "$env_out_openai" && \
               grep -q "IDE_AI_CLI=codex" <<< "$env_out_reattach" && \
               [ "$opt_out_reattach" = "codex" ] && \
               tmux display-message -p -t "$ai_pane" "#{pane_id}" >/dev/null 2>&1; then
                echo "PASS:bin/ide updates IDE_AI_CLI across codex/openai normalization, keeps AI pane alive on respawn, and preserves @ide_ai_cli on reattach without --agent"
            else
                echo "FAIL:bin/ide IDE_AI_CLI update:Failed to update/preserve IDE_AI_CLI=codex (opt=$opt_out_reattach)"
            fi

            # Verify native Neovim auto-reload (`autoread` + `SolarizedAutoRead` `checktime`) and `<leader>e` / `<leader>E` (`mini.files`)
            if command -v nvim >/dev/null 2>&1; then
                mkdir -p "$IDE_WS_3P/subdir"
                printf "before\n" > "$IDE_WS_3P/subdir/nested.txt"
                autoread_out="$(cd "$IDE_WS_3P" && nvim --headless -u "$SCRIPT_DIR/dotfiles/.config/nvim/init.lua" \
                    -c "edit $IDE_WS_3P/subdir/nested.txt" \
                    -c "lua vim.fn.writefile({ 'after_external_edit' }, '$IDE_WS_3P/subdir/nested.txt'); vim.cmd('checktime'); local line1 = vim.api.nvim_buf_get_lines(0, 0, 1, false)[1] or ''; local ar = vim.o.autoread and '1' or '0'; local me = vim.fn.maparg('<leader>e', 'n') ~= '' and '1' or '0'; local mE = vim.fn.maparg('<leader>E', 'n') ~= '' and '1' or '0'; io.stdout:write('AR:' .. ar .. ' LINE:' .. line1 .. ' ME:' .. me .. ' MEE:' .. mE)" \
                    -c "qa!" 2>&1 || true)"
                if grep -Fq "AR:1 LINE:after_external_edit ME:1 MEE:1" <<< "$autoread_out"; then
                    echo "PASS:Neovim enables autoread + checktime for external AI edits and binds <leader>e / <leader>E to mini.files explorer"
                else
                    echo "FAIL:Neovim autoread / mini.files keymaps:Expected AR:1 LINE:after_external_edit ME:1 MEE:1, got: $autoread_out"
                fi
            else
                echo "SKIP:Neovim autoread and mini.files headless runtime check|nvim not installed on runner|nvim"
            fi

            # Verify `bin/ide cd <subdir>` (including over a live PTY outside tmux) and `bin/ide cd --reset` update @ide_workdir and #{session_path} without respawning the AI pane
            mkdir -p "$IDE_WS_3P/subdir/sub2"
            ai_pid_before_cd="$(tmux display-message -p -t "$ai_pane" "#{pane_pid}")"
            "$SCRIPT_DIR/bin/ide" cd "$IDE_WS_3P/subdir" "ws_3pane_test" >/dev/null 2>&1
            wdir_after_dive="$(tmux show-options -qv -t "ws_3pane_test" @ide_workdir 2>/dev/null || true)"
            pty_cd_ok="1"
            if command -v python3 >/dev/null 2>&1; then
                pty_cd_ok="$(python3 - "$SCRIPT_DIR/bin/ide" "$IDE_WS_3P/subdir/sub2" "ws_3pane_test" <<'PY'
import os, pty, subprocess, sys
ide_bin, sub2, sess = sys.argv[1], sys.argv[2], sys.argv[3]
mfd, sfd = pty.openpty()
env = dict(os.environ)
env.pop("TMUX", None)
env.pop("TMUX_PANE", None)
try:
    r = subprocess.run([ide_bin, "cd", sub2, sess], stdin=sfd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=env, timeout=5.0)
    print("1" if r.returncode == 0 else f"rc={r.returncode}")
except subprocess.TimeoutExpired:
    print("timeout")
finally:
    os.close(mfd)
    os.close(sfd)
PY
)"
            fi
            wdir_after_pty_dive="$(tmux show-options -qv -t "ws_3pane_test" @ide_workdir 2>/dev/null || true)"
            sess_path_after_pty_dive="$(tmux display-message -p -t "=ws_3pane_test:" "#{session_path}" 2>/dev/null || true)"
            "$SCRIPT_DIR/bin/ide" cd --reset "ws_3pane_test" >/dev/null 2>&1
            wdir_after_reset="$(tmux show-options -qv -t "ws_3pane_test" @ide_workdir 2>/dev/null || true)"
            ai_pid_after_cd="$(tmux display-message -p -t "$ai_pane" "#{pane_pid}")"
            expected_dive_dir="$(cd "$IDE_WS_3P/subdir" && pwd -P)"
            expected_sub2_dir="$(cd "$IDE_WS_3P/subdir/sub2" && pwd -P)"
            expected_init_dir="$(cd "$IDE_WS_3P" && pwd -P)"
            if [ "$wdir_after_dive" = "$expected_dive_dir" ] && [ "$pty_cd_ok" = "1" ] && [ "$wdir_after_pty_dive" = "$expected_sub2_dir" ] && [ "$sess_path_after_pty_dive" = "$expected_sub2_dir" ] && [ "$wdir_after_reset" = "$expected_init_dir" ] && [ "$ai_pid_before_cd" = "$ai_pid_after_cd" ]; then
                echo "PASS:bin/ide cd <dir> and --reset synchronize @ide_workdir and #{session_path} across Editor and Shell (without hanging on PTY outside tmux) without killing or respawning the AI Agent pane"
            else
                echo "FAIL:bin/ide cd:Expected dive=$expected_dive_dir pty_cd=1($pty_cd_ok) sub2=$expected_sub2_dir($wdir_after_pty_dive/$sess_path_after_pty_dive) reset=$expected_init_dir($wdir_after_reset) ai_pid=$ai_pid_before_cd==$ai_pid_after_cd"
            fi

            # Verify `bin/ide _internal open-link` resolves session socket for file://#L<line>, filepath:line, trailing-colon compiler diagnostics (filepath:line:col:),
            # markdown [label](file:///...#L<start>-L<end>) in word, line-wrapped markdown [`label`](file:///truncated..., file URLs with parentheses,
            # Read(...) tool headers, collapsed 3-arg invocations (even when CWD has a subdir matching session_name), and workspace basename resolution
            printf "line1\nline2\nline3\n" > "$IDE_WS_3P/subdir/nested.txt"
            mkdir -p "$IDE_WS_3P/app/(auth)"
            printf "auth1\nauth2\nauth3\n" > "$IDE_WS_3P/app/(auth)/route.ts"
            sock_3p="$(tmux show-options -qv -t "ws_3pane_test" @ide_socket 2>/dev/null || true)"
            nvim_rpc_3p() {
                NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$sock_3p" "$@" </dev/null
            }
            link_nvim_pid=""
            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ]; then
                if ! wait_for_nvim_socket "$sock_3p" 60 1; then
                    nvim --clean --headless --listen "$sock_3p" </dev/null >/dev/null 2>&1 &
                    link_nvim_pid=$!
                    wait_for_nvim_socket "$sock_3p" 30 1 || true
                fi
            fi
            "$SCRIPT_DIR/bin/ide" _internal toggle "ws_3pane_test"
            if "$SCRIPT_DIR/bin/ide" _internal open-link "file://$IDE_WS_3P/subdir/nested.txt#L2" "" "$IDE_WS_3P" "ws_3pane_test"; then
                line_after_href="2"
                if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                    line_after_href="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                fi
                if "$SCRIPT_DIR/bin/ide" _internal open-link "" "(subdir/nested.txt:3:1):" "$IDE_WS_3P" "ws_3pane_test"; then
                    line_after_word="3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_word="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "[nested.txt](file://$IDE_WS_3P/subdir/nested.txt#L1-L3)" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_md="1"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_md="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "[\`nested.txt:3\`](file://$IDE_WS_3P/subdir/truncated_wrap" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_wrap="3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_wrap="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal park editor "ws_3pane_test"
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "nested.txt#L2-L3" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_base="2"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_base="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    mkdir -p "$IDE_WS_3P/ws_3pane_test"
                    (cd "$IDE_WS_3P" && "$SCRIPT_DIR/bin/ide" _internal open-link "nested.txt:3" "$IDE_WS_3P" "ws_3pane_test")
                    rmdir "$IDE_WS_3P/ws_3pane_test"
                    line_after_collapsed="3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_collapsed="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "Read($IDE_WS_3P/subdir/nested.txt:1)" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_tool="1"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_tool="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "[route.ts](file://$IDE_WS_3P/app/(auth)/route.ts#L2)" "$IDE_WS_3P" "ws_3pane_test"
                    buf_after_paren_file="route.ts:2"
                    buf_after_jump_back="nested.txt:1"
                    buf_after_jump_fwd="route.ts:2"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        bname="$(basename "$(nvim_rpc_3p --remote-expr "expand('%:p')" 2>/dev/null | tr -d '\r\n\"' || true)")"
                        bline="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                        buf_after_paren_file="${bname}:${bline}"
                        nvim_rpc_3p --remote-send "<C-\\><C-n><C-o>" >/dev/null 2>&1 || true
                        bname_back="$(basename "$(nvim_rpc_3p --remote-expr "expand('%:p')" 2>/dev/null | tr -d '\r\n\"' || true)")"
                        bline_back="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                        buf_after_jump_back="${bname_back}:${bline_back}"
                        nvim_rpc_3p --remote-send "<C-\\><C-n><C-i>" >/dev/null 2>&1 || true
                        bname_fwd="$(basename "$(nvim_rpc_3p --remote-expr "expand('%:p')" 2>/dev/null | tr -d '\r\n\"' || true)")"
                        bline_fwd="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                        buf_after_jump_fwd="${bname_fwd}:${bline_fwd}"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal open-link "file://myhost.local$IDE_WS_3P/subdir/nested.txt#L2:1-L3:5" "" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_host_col_hash="2"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_host_col_hash="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "subdir/nested.txt:L3" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_colon_l="3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_colon_l="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal open-link "file://$IDE_WS_3P/subdir/nested.txt#section:1" "\`nested.txt:2-3\`" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_href_word_line="2"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_href_word_line="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    printf "h1\nh2\nh3\n" > "$IDE_WS_3P/subdir/foo#bar.txt"
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "subdir/foo#bar.txt:3" "$IDE_WS_3P" "ws_3pane_test"
                    buf_after_hash_file="foo#bar.txt:3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        bname="$(basename "$(nvim_rpc_3p --remote-expr "expand('%:p')" 2>/dev/null | tr -d '\r\n\"' || true)")"
                        bline="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                        buf_after_hash_file="${bname}:${bline}"
                    fi
                    printf "# Intro\n\n### Linux & macOS\n" > "$IDE_WS_3P/subdir/doc.md"
                    "$SCRIPT_DIR/bin/ide" _internal open-link "subdir/doc.md#linux--macos" "" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_md_file_anchor="3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_md_file_anchor="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    "$SCRIPT_DIR/bin/ide" _internal open-link "#intro" "" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_md_anchor="1"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_md_anchor="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    OSC8_RULES_FILE="$TEMP_HOME/osc8_file_rules.sh"
                    cat > "$OSC8_RULES_FILE" <<SH
ide_resolve_link() {
    if [[ "\$1" =~ ^https://code\.example\.test/view/([^?]+)\?l=([0-9]+)\$ ]]; then
        printf 'file://%s/%s#L%s\n' "$IDE_WS_3P" "\${BASH_REMATCH[1]}" "\${BASH_REMATCH[2]}"
        return 0
    fi
    if [[ "\$1" == "//pkg/subdir/nested.txt:3" ]]; then
        printf 'file://%s/subdir/nested.txt#L3\n' "$IDE_WS_3P"
        return 0
    fi
    if [[ "\$1" == "//pkg/subdir/..." ]]; then
        printf 'file://%s/subdir/nested.txt#L1\n' "$IDE_WS_3P"
        return 0
    fi
    return 1
}
SH
                    IDE_LINK_RULES="$OSC8_RULES_FILE" "$SCRIPT_DIR/bin/ide" _internal open-link "https://code.example.test/view/subdir/nested.txt?l=2" "nested.txt" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_osc8_rule="2"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_osc8_rule="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    IDE_LINK_RULES="$OSC8_RULES_FILE" "$SCRIPT_DIR/bin/ide" _internal open-link "" "\`//pkg/subdir/nested.txt:3\`" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_root_ref="3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_root_ref="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    IDE_LINK_RULES="$OSC8_RULES_FILE" "$SCRIPT_DIR/bin/ide" _internal open-link "" "(//pkg/subdir/...)." "$IDE_WS_3P" "ws_3pane_test"
                    line_after_root_wildcard="1"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_root_wildcard="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    rm -f "$OSC8_RULES_FILE"
                    # Verify line-wrapped URLs in an unfocused tmux pane (e.g. broken after 'home-' onto an indented next line in $term_pane while $ed_pane is active)
                    # are stitched back together when clicking either the first line or the continuation line,
                    # and 1st-character split OSC 8 links (\e]8;id=...;file://...\e\\p\e]8;;\e\\arse_file_target) are recovered when clicking chars 2..N.
                    WRAP_BROWSER_OUT="$TEMP_HOME/wrap_browser.out"
                    WRAP_BROWSER_BIN="$TEMP_HOME/wrap_browser.sh"
                    printf '#!/usr/bin/env bash\necho "$1" >> "%s"\n' "$WRAP_BROWSER_OUT" > "$WRAP_BROWSER_BIN"
                    chmod +x "$WRAP_BROWSER_BIN"
                    tmux select-pane -t "$ed_pane"
                    tmux send-keys -t "$term_pane" " printf '  Submitted PR (https://github.com/lock14/home-\\n  settings/pull/118)\\n  Docs (https://github.com/folke/lazy.nvim/tree/main/\\n  subdir)\\n  \\033]8;id=test;file://$IDE_WS_3P/subdir/nested.txt#L3\\033\\\\p\\033]8;;\\033\\\\arse_file_target\\n  \\033]8;id=sep;file://$IDE_WS_3P/subdir/nested.txt#L2\\033\\\\#\\033]8;;\\033\\\\{mouse_hyperlink}\\n  \\033]8;id=wrap;file://$IDE_WS_3P/subdir/nested.txt#L3\\033\\\\w\\033]8;;\\033\\\\rapped_sym_\\n  continuation\\n  \\033[36m\\033]8;id=sgr;file://$IDE_WS_3P/subdir/nested.txt#L1\\033\\\\C\\033]8;;\\033\\\\lass\\033[39m.\\033[32mmethod\\033[0m\\n  \\033[32mfeat/pr-link\\033]8;;https://gitlab.com/org/project/-/merge_requests/42\\033\\\\\\033[90m@\\033[32m42\\033]8;;\\033\\\\*\\033[0m\\n'" C-m
                    for _ in $(seq 1 100); do
                        tmux capture-pane -p -t "$term_pane" 2>/dev/null | grep -Fq "feat/pr-link@42" && break
                        sleep 0.02
                    done
                    IDE_BROWSER="$WRAP_BROWSER_BIN" "$SCRIPT_DIR/bin/ide" _internal open-link "" "https://github.com/lock14/home-" "$IDE_WS_3P" "ws_3pane_test"
                    for _ in $(seq 1 100); do
                        [ "$(wc -l < "$WRAP_BROWSER_OUT" 2>/dev/null | tr -d ' ')" = "1" ] && break
                        sleep 0.02
                    done
                    IDE_BROWSER="$WRAP_BROWSER_BIN" "$SCRIPT_DIR/bin/ide" _internal open-link "" "settings/pull/118" "$IDE_WS_3P" "ws_3pane_test"
                    for _ in $(seq 1 100); do
                        [ "$(wc -l < "$WRAP_BROWSER_OUT" 2>/dev/null | tr -d ' ')" = "2" ] && break
                        sleep 0.02
                    done
                    IDE_BROWSER="$WRAP_BROWSER_BIN" "$SCRIPT_DIR/bin/ide" _internal open-link "" "subdir" "$IDE_WS_3P" "ws_3pane_test"
                    for _ in $(seq 1 100); do
                        [ "$(wc -l < "$WRAP_BROWSER_OUT" 2>/dev/null | tr -d ' ')" = "3" ] && break
                        sleep 0.02
                    done
                    IDE_BROWSER="$WRAP_BROWSER_BIN" "$SCRIPT_DIR/bin/ide" _internal open-link "" "feat/pr-link@42*" "$IDE_WS_3P" "ws_3pane_test"
                    for _ in $(seq 1 100); do
                        [ "$(wc -l < "$WRAP_BROWSER_OUT" 2>/dev/null | tr -d ' ')" = "4" ] && break
                        sleep 0.02
                    done
                    wrap_url_line1="$(sed -n '1p' "$WRAP_BROWSER_OUT" 2>/dev/null || true)"
                    wrap_url_line2="$(sed -n '2p' "$WRAP_BROWSER_OUT" 2>/dev/null || true)"
                    wrap_url_dir_tail="$(sed -n '3p' "$WRAP_BROWSER_OUT" 2>/dev/null || true)"
                    sfx_osc8_pr_url="$(sed -n '4p' "$WRAP_BROWSER_OUT" 2>/dev/null || true)"
                    rm -f "$WRAP_BROWSER_OUT" "$WRAP_BROWSER_BIN"
                    tmux select-pane -t "$term_pane"
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "parse_file_target" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_split_osc8="3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_split_osc8="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    tmux select-pane -t "$term_pane"
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "Class.method" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_split_sgr="1"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_split_sgr="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    tmux select-pane -t "$term_pane"
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "mouse_hyperlink" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_split_sep="2"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_split_sep="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    tmux select-pane -t "$term_pane"
                    "$SCRIPT_DIR/bin/ide" _internal open-link "" "continuation" "$IDE_WS_3P" "ws_3pane_test"
                    line_after_split_wrap="3"
                    if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                        line_after_split_wrap="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                    fi
                    # Verify tracked git basenames resolve via fast `git ls-files --cached` without walking `--others`,
                    # and stalled `git ls-files --others` calls time out cleanly without double-scanning on misses.
                    git_fast_ok="1"
                    if command -v git >/dev/null 2>&1; then
                        git_fast_ok="0"
                        REAL_GIT_BIN="$(command -v git)"
                        GIT_FAST_WS="$TEMP_HOME/git_fast_ws"
                        GIT_SLOW_MOCK="$TEMP_HOME/git_slow_mock"
                        mkdir -p "$GIT_FAST_WS/deep/pkg" "$GIT_SLOW_MOCK"
                        printf "tracked1\ntracked2\n" > "$GIT_FAST_WS/deep/pkg/tracked_fast.txt"
                        git -C "$GIT_FAST_WS" init -q
                        git -C "$GIT_FAST_WS" config user.email "test@example.com"
                        git -C "$GIT_FAST_WS" config user.name "Test"
                        git -C "$GIT_FAST_WS" add deep/pkg/tracked_fast.txt
                        git -C "$GIT_FAST_WS" -c commit.gpgsign=false commit -q --no-gpg-sign -m "init"
                        blob_sha="$(git -C "$GIT_FAST_WS" rev-parse HEAD:deep/pkg/tracked_fast.txt)"
                        printf '0 %s\tdeep/pkg/tracked_fast.txt\n100644 %s 1\tdeep/pkg/tracked_fast.txt\n100644 %s 2\tdeep/pkg/tracked_fast.txt\n100644 %s 3\tdeep/pkg/tracked_fast.txt\n' \
                            "$blob_sha" "$blob_sha" "$blob_sha" "$blob_sha" | git -C "$GIT_FAST_WS" update-index --index-info
                        cat > "$GIT_SLOW_MOCK/git" <<EOF
#!/usr/bin/env bash
for arg in "\$@"; do
    if [ "\$arg" = "--others" ]; then
        sleep 15
        exit 0
    fi
done
exec "$REAL_GIT_BIN" "\$@"
EOF
                        chmod +x "$GIT_SLOW_MOCK/git"
                        if PATH="$GIT_SLOW_MOCK:$PATH" run_with_timeout 8 "$SCRIPT_DIR/bin/ide" _internal open-link "" "tracked_fast.txt:2" "$GIT_FAST_WS" "ws_3pane_test" && \
                           PATH="$GIT_SLOW_MOCK:$PATH" run_with_timeout 8 "$SCRIPT_DIR/bin/ide" _internal open-link "" "missing_untracked_probe.txt:1" "$GIT_FAST_WS" "ws_3pane_test"; then
                            line_after_git_fast="2"
                            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                                line_after_git_fast="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                            fi
                            [ "$line_after_git_fast" = "2" ] && git_fast_ok="1"
                        fi
                        rm -rf "$GIT_FAST_WS" "$GIT_SLOW_MOCK"
                    fi
                    tmux select-pane -t "$ed_pane"
                    active_after_link="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
                    if [ "$active_after_link" = "$ed_pane" ] && [ "$git_fast_ok" = "1" ] && [ "$wrap_url_dir_tail" = "https://github.com/folke/lazy.nvim/tree/main/subdir" ] && [ "$line_after_href" = "2" ] && [ "$line_after_word" = "3" ] && [ "$line_after_md" = "1" ] && [ "$line_after_wrap" = "3" ] && [ "$line_after_base" = "2" ] && [ "$line_after_collapsed" = "3" ] && [ "$line_after_tool" = "1" ] && [ "$buf_after_paren_file" = "route.ts:2" ] && [ "$buf_after_jump_back" = "nested.txt:1" ] && [ "$buf_after_jump_fwd" = "route.ts:2" ] && [ "$line_after_host_col_hash" = "2" ] && [ "$line_after_colon_l" = "3" ] && [ "$line_after_href_word_line" = "2" ] && [ "$buf_after_hash_file" = "foo#bar.txt:3" ] && [ "$line_after_md_file_anchor" = "3" ] && [ "$line_after_md_anchor" = "1" ] && [ "$line_after_osc8_rule" = "2" ] && [ "$line_after_root_ref" = "3" ] && [ "$line_after_root_wildcard" = "1" ] && [ "$wrap_url_line1" = "https://github.com/lock14/home-settings/pull/118" ] && [ "$wrap_url_line2" = "https://github.com/lock14/home-settings/pull/118" ] && [ "$sfx_osc8_pr_url" = "https://gitlab.com/org/project/-/merge_requests/42" ] && [ "$line_after_split_osc8" = "3" ] && [ "$line_after_split_sgr" = "1" ] && [ "$line_after_split_sep" = "2" ] && [ "$line_after_split_wrap" = "3" ]; then
                        echo "PASS:bin/ide _internal open-link handles file://#L<line>, file://host/path#L<line>:<col>-L<end>:<col>, filepath:L<line>, file:// href + word:line-end, filenames with '#', Markdown #anchor and file.md#anchor heading jumps, ide_resolve_link http(s)://->file:// & //pkg/... rewrites, compiler paths (filepath:line:col:), markdown [label](file:///...#L1-L3), single-step jumplist Back/Forward (<C-o>/<C-i>, Mouse4/Mouse5), line-wrapped URLs across unfocused panes, 1st-character and suffix split OSC 8 links (recover_split_osc8_href including mid-token SGR, word-separator prefixes, <branch>@<N> PR links, and wrapped continuations), file URLs with parentheses, Read(...) tool headers, collapsed empty-href args (with matching CWD subdir), and workspace basenames (unparking Editor if hidden)"
                    else
                        echo "FAIL:bin/ide _internal open-link focus/line:Expected active=$ed_pane, paren=route.ts:2, jump_back=nested.txt:1, jump_fwd=route.ts:2, hash=foo#bar.txt:3, md_anchor=3/1, osc8_rule=2/3/1, wrapped URLs=https://github.com/lock14/home-settings/pull/118, sfx_pr=https://gitlab.com/org/project/-/merge_requests/42, split_osc8=3/1/2/3, and lines 2/3/1/3/2/3/1/2/3/2, got active=$active_after_link git_fast_ok=$git_fast_ok wrap_dir=$wrap_url_dir_tail href=$line_after_href word=$line_after_word md=$line_after_md wrap=$line_after_wrap base=$line_after_base collapsed=$line_after_collapsed tool=$line_after_tool paren=$buf_after_paren_file back=$buf_after_jump_back fwd=$buf_after_jump_fwd host_col=$line_after_host_col_hash colon_l=$line_after_colon_l href_word=$line_after_href_word_line hash=$buf_after_hash_file md_anchor=$line_after_md_file_anchor/$line_after_md_anchor osc8_rule=$line_after_osc8_rule/$line_after_root_ref/$line_after_root_wildcard wrap1=$wrap_url_line1 wrap2=$wrap_url_line2 sfx_pr=$sfx_osc8_pr_url split_osc8=$line_after_split_osc8/$line_after_split_sgr/$line_after_split_sep/$line_after_split_wrap"
                    fi
                else
                    echo "FAIL:bin/ide _internal open-link filepath:line:col::Command failed on filepath:line:col:"
                fi
            else
                echo "FAIL:bin/ide _internal open-link file://#L<line>:Command failed on file://#L<line>"
            fi

            # Verify `bin/ide open [-p|--preview] <file> [line]`, `file:line:col`, `file#Lline`, and literal colon filenames
            printf "c1\nc2\nc3\n" > "$IDE_WS_3P/subdir/colon:file.txt"
            tmux select-pane -t "$ai_pane"
            "$SCRIPT_DIR/bin/ide" open "$IDE_WS_3P/subdir/nested.txt" 3 "ws_3pane_test"
            open_pos_focus="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            open_pos_line="3"
            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                open_pos_line="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
            fi
            tmux select-pane -t "$ai_pane"
            (cd /tmp && "$SCRIPT_DIR/bin/ide" open "subdir/nested.txt:2:1" "ws_3pane_test")
            open_col_focus="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            open_col_line="2"
            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                open_col_line="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
            fi
            tmux select-pane -t "$ai_pane"
            "$SCRIPT_DIR/bin/ide" open --preview "$IDE_WS_3P/subdir/nested.txt" 1 "ws_3pane_test"
            prev_pos_focus="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            prev_pos_line="1"
            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                prev_pos_line="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
            fi
            (cd /tmp && "$SCRIPT_DIR/bin/ide" open -p "subdir/nested.txt#L3" "ws_3pane_test")
            prev_hash_focus="$(tmux display-message -p -t "$main_win" "#{pane_id}")"
            prev_hash_line="3"
            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                prev_hash_line="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
            fi
            "$SCRIPT_DIR/bin/ide" open "$IDE_WS_3P/subdir/colon:file.txt" 2 "ws_3pane_test"
            colon_buf="colon:file.txt:2"
            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                cbname="$(basename "$(nvim_rpc_3p --remote-expr "expand('%:p')" 2>/dev/null | tr -d '\r\n\"' || true)")"
                cbline="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                colon_buf="${cbname}:${cbline}"
            fi
            mkdir -p "$IDE_WS_3P/dir:v1"
            printf "m1\nm2\nm3\n" > "$IDE_WS_3P/dir:v1/colon:mod.txt"
            "$SCRIPT_DIR/bin/ide" open "$IDE_WS_3P/dir:v1/colon:mod.txt:3" "ws_3pane_test"
            colon_dir_buf="colon:mod.txt:3"
            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                cdbname="$(basename "$(nvim_rpc_3p --remote-expr "expand('%:p')" 2>/dev/null | tr -d '\r\n\"' || true)")"
                cdbline="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                colon_dir_buf="${cdbname}:${cdbline}"
            fi
            stale_rpc_healed="ok"
            if command -v nvim >/dev/null 2>&1 && [ -n "$sock_3p" ] && [ -S "$sock_3p" ]; then
                STALE_RPC_DIR="$TEMP_HOME/stale_rpc_cwd"
                mkdir -p "$STALE_RPC_DIR"
                nvim_rpc_3p --remote-expr "luaeval('(function() vim.fn.chdir(\"$STALE_RPC_DIR\"); vim.env.PWD = \"$IDE_WS_3P\" end)()')" >/dev/null 2>&1 || true
                rmdir "$STALE_RPC_DIR" 2>/dev/null || true
                "$SCRIPT_DIR/bin/ide" _internal open-link "" "subdir/nested.txt:3" "/detached-mount/$(basename "$IDE_WS_3P")" "ws_3pane_test"
                rpc_healed_cwd="$(nvim_rpc_3p --remote-expr "luaeval('(vim.uv or vim.loop).cwd() or \"nil\"')" 2>/dev/null | tr -d '\r\n\"' || true)"
                rpc_healed_line="$(nvim_rpc_3p --remote-expr "line('.')" 2>/dev/null | tr -cd '0-9' || true)"
                if [ "$rpc_healed_cwd" != "$IDE_WS_3P" ] || [ "$rpc_healed_line" != "3" ]; then
                    stale_rpc_healed="bad:$rpc_healed_cwd:$rpc_healed_line"
                fi
            fi
            if [ "$open_pos_focus" = "$ed_pane" ] && [ "$open_pos_line" = "3" ] && \
               [ "$open_col_focus" = "$ed_pane" ] && [ "$open_col_line" = "2" ] && \
               [ "$prev_pos_focus" = "$ai_pane" ] && [ "$prev_pos_line" = "1" ] && \
               [ "$prev_hash_focus" = "$ai_pane" ] && [ "$prev_hash_line" = "3" ] && \
               [ "$colon_buf" = "colon:file.txt:2" ] && \
               [ "$colon_dir_buf" = "colon:mod.txt:3" ] && \
               [ "$stale_rpc_healed" = "ok" ]; then
                echo "PASS:bin/ide open and open -p/--preview support optional [LINE], file:line:col, file#Lline, workspace-relative paths, literal colon paths/filenames, detached-mount CWD remapping, and RPC stale-CWD healing while preserving non-focus preview"
            else
                echo "FAIL:bin/ide open/--preview:Expected ed=$ed_pane ai=$ai_pane lines 3/2/1/3 colon:file.txt:2 colon:mod.txt:3 rpc=ok, got open_pos=$open_pos_focus:$open_pos_line open_col=$open_col_focus:$open_col_line prev_pos=$prev_pos_focus:$prev_pos_line prev_hash=$prev_hash_focus:$prev_hash_line colon=$colon_buf colon_dir=$colon_dir_buf rpc=$stale_rpc_healed"
            fi

            if [ -n "$link_nvim_pid" ]; then
                kill "$link_nvim_pid" 2>/dev/null || true
                rm -f "$sock_3p"
            fi

            # Verify `bin/ide _internal copy`, `bin/ide _internal paste`, SSH URL OSC 52 copy, and local <-> SSH session re-attachment env sync
            COPY_MOCK_DIR="$(mktemp -d)"
            cat > "$COPY_MOCK_DIR/xsel" <<'SH'
#!/usr/bin/env bash
[ "${DISPLAY:-}" = ":99" ] || exit 1
if [ "${1:-}" = "-ib" ]; then
    cat > "$COPY_XSEL_OUT"
    exit 0
fi
if [ "${1:-}" = "-ob" ]; then
    printf "from-xsel-clipboard"
    exit 0
fi
if [ "${1:-}" = "-op" ]; then
    printf "from-xsel-primary"
    exit 0
fi
exit 1
SH
            cat > "$COPY_MOCK_DIR/xclip" <<'SH'
#!/usr/bin/env bash
exit 1
SH
            cat > "$COPY_MOCK_DIR/wl-copy" <<'SH'
#!/usr/bin/env bash
cat >/dev/null
exit 0
SH
            cat > "$COPY_MOCK_DIR/pbcopy" <<'SH'
#!/usr/bin/env bash
cat >/dev/null
exit 0
SH
            cat > "$COPY_MOCK_DIR/pbpaste" <<'SH'
#!/usr/bin/env bash
exit 1
SH
            cat > "$COPY_MOCK_DIR/open" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$COPY_BROWSER_OUT"
exit 0
SH
            cat > "$COPY_MOCK_DIR/xdg-open" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$COPY_BROWSER_OUT"
exit 0
SH
            chmod +x "$COPY_MOCK_DIR/xsel" "$COPY_MOCK_DIR/xclip" "$COPY_MOCK_DIR/wl-copy" "$COPY_MOCK_DIR/pbcopy" "$COPY_MOCK_DIR/pbpaste" "$COPY_MOCK_DIR/open" "$COPY_MOCK_DIR/xdg-open"
            tmux set-environment -t "=ws_3pane_test" -r DISPLAY 2>/dev/null || true
            for ssh_v in SSH_CONNECTION SSH_TTY SSH_CLIENT; do
                tmux set-environment -g -r "$ssh_v" 2>/dev/null || true
                tmux set-environment -t "=ws_3pane_test" -r "$ssh_v" 2>/dev/null || true
            done
            tmux set-environment -g DISPLAY ":99"
            printf "solarized-clipboard-payload" | env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT COPY_XSEL_OUT="$COPY_MOCK_DIR/xsel_out" PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal copy
            copy_tmux_got="$(tmux show-buffer 2>/dev/null || true)"
            copy_xsel_got="$(cat "$COPY_MOCK_DIR/xsel_out" 2>/dev/null || true)"
            rm -f "$COPY_MOCK_DIR/xsel_out"
            printf "ssh-copy-payload" | env -u DISPLAY SSH_CONNECTION="10.0.0.1 1234 10.0.0.2 22" COPY_XSEL_OUT="$COPY_MOCK_DIR/xsel_out" PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal copy
            copy_ssh_tmux_got="$(tmux show-buffer 2>/dev/null || true)"
            copy_ssh_xsel_got="$(cat "$COPY_MOCK_DIR/xsel_out" 2>/dev/null || true)"
            env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal paste "$term_pane"
            paste_local_got="$(tmux show-buffer 2>/dev/null || true)"
            tmux set-buffer "from-tmux-ssh-buf"
            env -u DISPLAY SSH_CONNECTION="10.0.0.1 1234 10.0.0.2 22" PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal paste "$term_pane"
            paste_ssh_got="$(tmux show-buffer 2>/dev/null || true)"
            # Simulate re-attaching to the existing local session over SSH (`ide --detach "$IDE_WS_3P"`)
            env -u DISPLAY -u WAYLAND_DISPLAY -u XAUTHORITY SSH_CONNECTION="10.0.0.1 4321 10.0.0.2 22" "$SCRIPT_DIR/bin/ide" --detach "$IDE_WS_3P"
            rm -f "$COPY_MOCK_DIR/xsel_out"
            printf "ssh-reattach-copy" | env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT COPY_XSEL_OUT="$COPY_MOCK_DIR/xsel_out" PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal copy
            copy_ssh_sess_tmux_got="$(tmux show-buffer 2>/dev/null || true)"
            copy_ssh_sess_xsel_got="$(cat "$COPY_MOCK_DIR/xsel_out" 2>/dev/null || true)"
            tmux set-buffer "from-tmux-ssh-sess-env"
            env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal paste "$term_pane"
            paste_ssh_sess_got="$(tmux show-buffer 2>/dev/null || true)"
            env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT -u IDE_BROWSER COPY_BROWSER_OUT="$COPY_MOCK_DIR/browser_out" PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal open-link "https://example.com/ssh-osc52" "" "$IDE_WS_3P" "ws_3pane_test"
            ssh_url_buf_got="$(tmux show-buffer 2>/dev/null || true)"
            ssh_browser_got="$(cat "$COPY_MOCK_DIR/browser_out" 2>/dev/null || true)"
            # Simulate re-attaching back on local desktop (`DISPLAY=:99`, no `SSH_*`, clearing stale session `WAYLAND_DISPLAY=wayland-stale`),
            # and verify session-scoped DISPLAY/SSH_CONNECTION isolation (attaching sibling session over SSH must NOT wipe DISPLAY on ws_3pane_test!)
            tmux set-environment -t "=ws_3pane_test" WAYLAND_DISPLAY "wayland-stale"
            tmux set-environment -gu WAYLAND_DISPLAY 2>/dev/null || true
            env -u WAYLAND_DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT DISPLAY=":99" "$SCRIPT_DIR/bin/ide" --detach "$IDE_WS_3P"
            wayland_after_reattach="$(tmux show-environment -t "=ws_3pane_test" WAYLAND_DISPLAY 2>/dev/null || true)"
            IDE_WS_SSH_SIB="$TEMP_HOME/ws_ssh_sib"
            mkdir -p "$IDE_WS_SSH_SIB"
            env -u DISPLAY -u WAYLAND_DISPLAY -u XAUTHORITY SSH_CONNECTION="10.0.0.9 5555 10.0.0.2 22" "$SCRIPT_DIR/bin/ide" --detach "$IDE_WS_SSH_SIB"
            sib_local_disp="$(tmux show-environment -t "=ws_3pane_test" DISPLAY 2>/dev/null || true)"
            sib_ssh_conn="$(tmux show-environment -t "=ws_ssh_sib" SSH_CONNECTION 2>/dev/null || true)"
            glob_ssh_conn="$(tmux show-environment -g SSH_CONNECTION 2>/dev/null || true)"
            # Verify _internal copy in SSH sibling session does NOT leak to local xsel even while ws_3pane_test has DISPLAY=:99!
            rm -f "$COPY_MOCK_DIR/xsel_out"
            printf "sib-ssh-copy" | env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT COPY_XSEL_OUT="$COPY_MOCK_DIR/xsel_out" PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal copy "ws_ssh_sib"
            sib_ssh_xsel_leak="$(cat "$COPY_MOCK_DIR/xsel_out" 2>/dev/null || true)"
            tmux kill-session -t "=ws_ssh_sib" 2>/dev/null || true
            rm -rf "$IDE_WS_SSH_SIB"
            if [ "$sib_local_disp" != "DISPLAY=:99" ] || [ "$sib_ssh_conn" != "SSH_CONNECTION=10.0.0.9 5555 10.0.0.2 22" ] || [[ "$glob_ssh_conn" == "SSH_CONNECTION=10.0.0.9"* ]] || [ -n "$sib_ssh_xsel_leak" ]; then
                wayland_after_reattach="wayland-stale-sib-leak:$sib_local_disp|$sib_ssh_conn|$glob_ssh_conn|$sib_ssh_xsel_leak"
            fi
            rm -f "$COPY_MOCK_DIR/xsel_out"
            printf "local-reattach-copy" | env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT COPY_XSEL_OUT="$COPY_MOCK_DIR/xsel_out" PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal copy "ws_3pane_test"
            copy_reattach_local_xsel_got="$(cat "$COPY_MOCK_DIR/xsel_out" 2>/dev/null || true)"
            tmux set-buffer "stale-ssh-buf"
            env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal paste "$term_pane"
            paste_reattach_local_got="$(tmux show-buffer 2>/dev/null || true)"
            # Verify Wayland wl-paste MIME filtering: image/png-only clipboard never dumps binary bytes into tmux paste-buffer, while text/plain;charset=utf-8 pastes cleanly
            cat > "$COPY_MOCK_DIR/wl-paste" <<'SH'
#!/usr/bin/env bash
if [ "${1:-}" = "--primary" ]; then
    exit 1
fi
if [ "${1:-}" = "--list-types" ]; then
    if [ "${MOCK_WL_MODE:-}" = "image" ]; then
        printf 'image/png\n'
    else
        printf 'image/png\ntext/plain;charset=utf-8\ntext/plain\n'
    fi
    exit 0
fi
if [ "${1:-}" = "--type" ]; then
    if [ "${MOCK_WL_MODE:-}" != "image" ] && [[ "${2:-}" == text/* ]]; then
        printf 'from-wayland-text-mime'
        exit 0
    fi
    exit 1
fi
printf '\x89PNG\r\n\x1a\nbinary-garbage'
exit 0
SH
            chmod +x "$COPY_MOCK_DIR/wl-paste"
            tmux set-environment -t "=ws_3pane_test" -r DISPLAY 2>/dev/null || true
            tmux set-environment -gu DISPLAY 2>/dev/null || true
            tmux set-buffer "wayland-fallback-safe"
            MOCK_WL_MODE="image" WAYLAND_DISPLAY="wayland-99" env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal paste "$term_pane"
            paste_wl_img_got="$(tmux show-buffer 2>/dev/null || true)"
            MOCK_WL_MODE="text" WAYLAND_DISPLAY="wayland-99" env -u DISPLAY -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT PATH="$COPY_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/ide" _internal paste "$term_pane"
            paste_wl_txt_got="$(tmux show-buffer 2>/dev/null || true)"
            rm -rf "$COPY_MOCK_DIR"
            if [ "$copy_tmux_got" = "solarized-clipboard-payload" ] && [ "$copy_xsel_got" = "solarized-clipboard-payload" ] && \
               [ "$copy_ssh_tmux_got" = "ssh-copy-payload" ] && [ -z "$copy_ssh_xsel_got" ] && \
               [ "$paste_local_got" = "from-xsel-clipboard" ] && [ "$paste_ssh_got" = "from-tmux-ssh-buf" ] && \
               [ "$copy_ssh_sess_tmux_got" = "ssh-reattach-copy" ] && [ -z "$copy_ssh_sess_xsel_got" ] && \
               [ "$paste_ssh_sess_got" = "from-tmux-ssh-sess-env" ] && \
               [ "$ssh_url_buf_got" = "https://example.com/ssh-osc52" ] && [ -z "$ssh_browser_got" ] && \
               [[ "$wayland_after_reattach" != *"wayland-stale"* ]] && \
               [ "$copy_reattach_local_xsel_got" = "local-reattach-copy" ] && \
               [ "$paste_reattach_local_got" = "from-xsel-clipboard" ] && \
               [ "$paste_wl_img_got" = "wayland-fallback-safe" ] && \
               [ "$paste_wl_txt_got" = "from-wayland-text-mime" ]; then
                echo "PASS:bin/ide _internal copy discovers DISPLAY from tmux and broadcasts to OSC 52 + X11 (skipping X11 over SSH), _internal paste prioritizes CLIPBOARD over PRIMARY on local desktop, filters Wayland wl-paste to text MIME types, and uses tmux buffer over SSH, _internal open-link copies URLs via OSC 52 without launching local browsers over SSH, and local <-> SSH re-attachment synchronizes session & global env"
            else
                echo "FAIL:bin/ide _internal copy / paste:Expected copy='solarized-clipboard-payload', ssh_copy='ssh-copy-payload' (xsel=''), paste_local='from-xsel-clipboard', paste_ssh='from-tmux-ssh-buf', copy_ssh_sess='ssh-reattach-copy' (xsel=''), paste_ssh_sess='from-tmux-ssh-sess-env', ssh_url='https://example.com/ssh-osc52' (browser=''), wayland!='WAYLAND_DISPLAY=wayland-stale', copy_reattach_local='local-reattach-copy', reattach_local='from-xsel-clipboard', wl_img='wayland-fallback-safe', wl_txt='from-wayland-text-mime', got tmux='$copy_tmux_got' xsel='$copy_xsel_got' ssh_tmux='$copy_ssh_tmux_got' ssh_xsel='$copy_ssh_xsel_got' local='$paste_local_got' ssh='$paste_ssh_got' ssh_sess_copy='$copy_ssh_sess_tmux_got/$copy_ssh_sess_xsel_got' ssh_sess='$paste_ssh_sess_got' ssh_url='$ssh_url_buf_got' browser='$ssh_browser_got' wayland='$wayland_after_reattach' copy_reattach='$copy_reattach_local_xsel_got' reattach_local='$paste_reattach_local_got' wl_img='$paste_wl_img_got' wl_txt='$paste_wl_txt_got'"
            fi

            # Verify dotfiles/.tmux.conf copy-command executes cleanly under POSIX /bin/sh (dash) from tmux copy-pipe-no-clear
            # (invoking ~/.local/bin/ide _internal copy and falling back to POSIX xsel -ip/-ib when ide is absent)
            CC_TMP="$(mktemp -d)"
            CC_HOME="$CC_TMP/home"
            CC_FALLBACK_HOME="$CC_TMP/fallback_home"
            CC_XSEL_BIN="$CC_TMP/xsel_bin"
            mkdir -p "$CC_HOME/.local/bin" "$CC_FALLBACK_HOME" "$CC_XSEL_BIN"
            cat > "$CC_HOME/.local/bin/ide" <<SH
#!/usr/bin/env bash
if [ "\${1:-}" = "_internal" ] && [ "\${2:-}" = "copy" ]; then
    cat > "$CC_TMP/ide_copy_got"
fi
exit 0
SH
            cat > "$CC_XSEL_BIN/xsel" <<SH
#!/usr/bin/env bash
if [ "\${1:-}" = "-ip" ]; then
    cat > "$CC_TMP/xsel_prim_got"
elif [ "\${1:-}" = "-ib" ]; then
    cat > "$CC_TMP/xsel_clip_got"
fi
exit 0
SH
            chmod +x "$CC_HOME/.local/bin/ide" "$CC_XSEL_BIN/xsel"
            (
                export TMUX_TMPDIR="$CC_TMP/tmux"
                export XDG_RUNTIME_DIR="$CC_TMP/rt"
                mkdir -p "$TMUX_TMPDIR" "$XDG_RUNTIME_DIR"
                unset TMUX TMUX_PANE NVIM_IDE_SOCKET
                HOME="$CC_HOME" tmux -f "$SCRIPT_DIR/dotfiles/.tmux.conf" new-session -d -s cc_test "printf 'tmux-copy-pipe-posix-ok'; sleep 30"
                for _cc_i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
                    cc_cap="$(tmux capture-pane -p -t "=cc_test:" 2>/dev/null || true)"
                    grep -Fq "tmux-copy-pipe-posix-ok" <<< "$cc_cap" && break
                    sleep 0.05
                done
                tmux copy-mode -t "=cc_test:"
                tmux send-keys -t "=cc_test:" -X select-line
                tmux send-keys -t "=cc_test:" -X copy-pipe-no-clear
                for _cc_i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
                    [ -s "$CC_TMP/ide_copy_got" ] && break
                    sleep 0.05
                done
                tmux kill-server >/dev/null 2>&1 || true
            )
            cc_cmd_str="$(sed -n "s/^set -s copy-command '\(.*\)'$/\1/p" "$SCRIPT_DIR/dotfiles/.tmux.conf")"
            printf "xsel-fallback-posix-ok" | env -u SSH_CONNECTION -u SSH_TTY -u SSH_CLIENT HOME="$CC_FALLBACK_HOME" DISPLAY=":99" PATH="$CC_XSEL_BIN:/usr/bin:/bin" /bin/sh -c "$cc_cmd_str"
            cc_ide_got="$(tr -d '\r\n' < "$CC_TMP/ide_copy_got" 2>/dev/null || true)"
            cc_xsel_prim="$(cat "$CC_TMP/xsel_prim_got" 2>/dev/null || true)"
            cc_xsel_clip="$(cat "$CC_TMP/xsel_clip_got" 2>/dev/null || true)"
            rm -rf "$CC_TMP"
            if [ "$cc_ide_got" = "tmux-copy-pipe-posix-ok" ] && \
               [ "$cc_xsel_prim" = "xsel-fallback-posix-ok" ] && \
               [ "$cc_xsel_clip" = "xsel-fallback-posix-ok" ]; then
                echo "PASS:dotfiles/.tmux.conf copy-command executes cleanly under POSIX /bin/sh from tmux copy-pipe-no-clear (invoking ide _internal copy and POSIX xsel fallback)"
            else
                echo "FAIL:dotfiles/.tmux.conf copy-command POSIX execution:Expected ide='tmux-copy-pipe-posix-ok', xsel_prim/clip='xsel-fallback-posix-ok', got ide='$cc_ide_got' prim='$cc_xsel_prim' clip='$cc_xsel_clip'"
            fi

            # Verify untagged pane recovery and self-healing Editor
            tmux set-option -u -t "ws_3pane_test" @ide_term_pane 2>/dev/null || true
            tmux set-environment -t "ws_3pane_test" -r IDE_TERM_PANE 2>/dev/null || true
            tmux set-option -p -u -t "$term_pane" @ide_role 2>/dev/null || true
            "$SCRIPT_DIR/bin/ide" _internal show term "ws_3pane_test"
            recovered_term_pane="$(tmux show-options -qv -t "ws_3pane_test" @ide_term_pane 2>/dev/null || true)"
            recovered_pane_cnt="$(tmux list-panes -t "$main_win" | wc -l | tr -d ' ')"

            tmux kill-pane -t "$ed_pane" 2>/dev/null || true
            "$SCRIPT_DIR/bin/ide" _internal focus editor "ws_3pane_test"
            healed_ed_pane="$(tmux show-options -qv -t "ws_3pane_test" @ide_editor_pane 2>/dev/null || true)"
            healed_ed_left="$(tmux display-message -p -t "$healed_ed_pane" "#{pane_left}" 2>/dev/null || echo 0)"
            healed_ed_top="$(tmux display-message -p -t "$healed_ed_pane" "#{pane_top}" 2>/dev/null || echo 1)"
            healed_pane_cnt="$(tmux list-panes -t "$main_win" | wc -l | tr -d ' ')"
            tmux respawn-pane -k -t "$healed_ed_pane" 2>/dev/null || true
            tmux set-option -p -u -t "$healed_ed_pane" @ide_nvim_launch_ts 2>/dev/null || true
            rm -f "$sock_3p"
            REVIVE_STUB_DIR="$TEMP_HOME/revive_nvim_stub"
            mkdir -p "$REVIVE_STUB_DIR"
            printf '#!/usr/bin/env bash\nexit 0\n' > "$REVIVE_STUB_DIR/nvim"
            chmod +x "$REVIVE_STUB_DIR/nvim"
            PATH="$PATH:$REVIVE_STUB_DIR" "$SCRIPT_DIR/bin/ide" _internal show editor "ws_3pane_test"
            rm -rf "$REVIVE_STUB_DIR"
            revived_active_pane="$(tmux display-message -p -t "$main_win" "#{pane_id}" 2>/dev/null || true)"
            if [ "$recovered_pane_cnt" = "3" ] && [ "$recovered_term_pane" = "$term_pane" ] && \
               [ "$healed_pane_cnt" = "3" ] && [ "${healed_ed_left:-0}" -gt 0 ] && [ "${healed_ed_top:-1}" = "0" ] && \
               [ "$revived_active_pane" = "$healed_ed_pane" ]; then
                echo "PASS:bin/ide recovers untagged existing panes without duplicating, self-heals Right Full-Height Editor pane if closed, and revives exited Neovim in-place on _internal show editor"
            else
                echo "FAIL:bin/ide Editor pane self-heal / untagged recovery:Expected recovered_term=$term_pane (got $recovered_term_pane, panes=$recovered_pane_cnt), 3 panes with healed Right Editor at left>0,top=0 (got panes=$healed_pane_cnt left=$healed_ed_left top=$healed_ed_top), and revived Editor active=$healed_ed_pane (got active=$revived_active_pane)"
            fi

            # Verify ResolveNvimBin numerical version sorting (0.11.0 chosen over 0.9.5 when multiple versions exist)
            if (cd "$SCRIPT_DIR" && go test -count=1 -run TestResolveNvimBinNumericSort ./internal/nvimrpc >/dev/null 2>&1); then
                echo "PASS:bin/ide ResolveNvimBin sorts mise neovim versions numerically (0.11.0 preferred over 0.9.5)"
            else
                echo "FAIL:bin/ide ResolveNvimBin version sort:TestResolveNvimBinNumericSort failed"
            fi

            "$SCRIPT_DIR/bin/ide" quit --force "ws_3pane_test" >/dev/null 2>&1
            if ! tmux has-session -t "ws_3pane_test" 2>/dev/null; then
                echo "PASS:bin/ide quit terminates the entire IDE workspace session cleanly"
            else
                echo "FAIL:bin/ide quit:Session ws_3pane_test still exists after quit"
                "$SCRIPT_DIR/bin/ide" quit --force "ws_3pane_test" >/dev/null 2>&1
            fi
        else
            echo "FAIL:bin/ide 3-pane creation:Session ws_3pane_test was not created"
        fi
    ) > "$MAIN_WS_OUT" &
    PID_MAIN_WS=$!

    # Sub-suite B: `ide --quit` isolation, Editor `:Q` self-quit, Editor argument forwarding, untargeted quit guards, and exact `=NAME` targets (on $QUIT_TMPDIR)
    (
        export TMUX_TMPDIR="$QUIT_TMPDIR"
        export XDG_RUNTIME_DIR="$QUIT_TMPDIR"
        unset TMUX TMUX_PANE
        session_alive() { tmux has-session -t "=$1" 2>/dev/null; }
        all_alive() {
            local s
            for s in "$@"; do session_alive "$s" || return 1; done
        }
        pane_of() { tmux display-message -p -t "$1:" '#{pane_id}' 2>/dev/null || true; }
        tmux_env_of() { tmux display-message -p -t "$1:" '#{socket_path},#{pid},#{session_id}' 2>/dev/null | tr -d '$' || true; }
        tmux new-session -d -s "plain-bystander" -x 120 -y 40
        tmux new-session -d -s "ide-bystander" -x 120 -y 40
        tmux set-option -t "=ide-bystander:" @ide_session "ide-bystander"

        if command -v nvim >/dev/null 2>&1; then
            QUIT_HOME="$TEMP_HOME/quit_stub_home"
            QUIT_LOG="$TEMP_HOME/quit_stub.log"
            QUIT_SOCK="$TEMP_HOME/quit_editor.sock"
            mkdir -p "$QUIT_HOME/.local/bin"
            printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >> %q\n' "$QUIT_LOG" > "$QUIT_HOME/.local/bin/ide"
            chmod +x "$QUIT_HOME/.local/bin/ide"
            : > "$QUIT_LOG"
            tmux new-session -d -s "quit-editor" -x 120 -y 40 -e "NVIM_IDE_SOCKET=$QUIT_SOCK" -e "NVIM_TS_SKIP_AUTO_INSTALL=1" \
                "nvim --headless -i NONE -u '$SCRIPT_DIR/dotfiles/.config/nvim/init.lua' --listen '$QUIT_SOCK' -c \"lua vim.env.HOME = '$QUIT_HOME'\""
            tmux set-option -t "=quit-editor:" @ide_socket "$QUIT_SOCK"

            SELF_HOME="$TEMP_HOME/quit_self_home"
            SELF_LOG="$TEMP_HOME/quit_self.log"
            SELF_SOCK="$TEMP_HOME/quit_self.sock"
            mkdir -p "$SELF_HOME/.local/bin"
            printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >> %q\nexec %q "$@"\n' "$SELF_LOG" "$SCRIPT_DIR/bin/ide" > "$SELF_HOME/.local/bin/ide"
            chmod +x "$SELF_HOME/.local/bin/ide"
            : > "$SELF_LOG"
            tmux new-session -d -s "quit-self" -x 120 -y 40 -e "NVIM_IDE_SOCKET=$SELF_SOCK" -e "IDE_SESSION=quit-self" -e "NVIM_TS_SKIP_AUTO_INSTALL=1" \
                "nvim --headless -i NONE -u '$SCRIPT_DIR/dotfiles/.config/nvim/init.lua' --listen '$SELF_SOCK' -c \"lua vim.env.HOME = '$SELF_HOME'\""
            tmux split-window -d -t "quit-self:" "sleep 600"
            tmux set-option -t "=quit-self:" @ide_socket "$SELF_SOCK"

            ARGS_HOME="$TEMP_HOME/editor_args_home"
            ARGS_LOG="$TEMP_HOME/editor_args.log"
            ARGS_DIR="$TEMP_HOME/editor_args_dir"
            mkdir -p "$ARGS_HOME/.local/bin" "$ARGS_HOME/space home/.local/bin" "$ARGS_DIR"
            printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >> %q\n' "$ARGS_LOG" > "$ARGS_HOME/.local/bin/ide"
            printf '#!/usr/bin/env bash\nexit 0\n' > "$ARGS_HOME/space home/.local/bin/ide"
            chmod +x "$ARGS_HOME/.local/bin/ide" "$ARGS_HOME/space home/.local/bin/ide"
            : > "$ARGS_LOG"
            cat > "$TEMP_HOME/editor_args.lua" <<LUA
vim.env.HOME = [[$ARGS_HOME]]
local function as(sess, fn) vim.env.IDE_SESSION = sess; pcall(fn) end
as("args-sess", function() vim.cmd("Q") end)
as("args-sess", function() vim.cmd("Q!") end)
as("args-sess", function() vim.cmd("Q target-a target-b") end)
as("args-sess", function() vim.cmd("Q! target-a target-b") end)
as("args-sess", function() vim.cmd("IdeCd $ARGS_DIR") end)
as("args-sess", function() vim.fn.maparg("<leader>a", "n", false, true).callback() end)
as("args-sess", function() vim.fn.maparg("<M-E>", "n", false, true).callback() end)
as("args-sess", function() vim.fn.maparg("<M-H>", "n", false, true).callback() end)
as(nil, function() vim.cmd("Q") end)
as("", function() vim.cmd("Q") end)
local captured_popup_cmd = nil
local orig_jobstart = vim.fn.jobstart
vim.fn.jobstart = function(cmd, opts)
    if type(cmd) == "table" and cmd[1] == "tmux" then
        captured_popup_cmd = table.concat(cmd, "|")
        return 1
    end
    return orig_jobstart(cmd, opts)
end
vim.env.HOME = [[$ARGS_HOME/space home]]
vim.env.TMUX_PANE = "%42"
vim.fn.maparg("<leader>?", "n", false, true).callback()
vim.fn.writefile({ captured_popup_cmd or "" }, [[$TEMP_HOME/popup_cmd.log]])
vim.cmd("qa!")
LUA
            TMUX="$TEMP_HOME/no-such-tmux,1,0" NVIM_IDE_SOCKET="$TEMP_HOME/no-such.sock" run_with_timeout 30 \
                nvim --headless -u "$SCRIPT_DIR/dotfiles/.config/nvim/init.lua" -c "source $TEMP_HOME/editor_args.lua" -c 'qa!' >/dev/null 2>&1 &
            PID_ARGS_NVIM=$!

            wait_for_nvim_socket "$QUIT_SOCK" 200 1 || true
            "$SCRIPT_DIR/bin/ide" quit "quit-editor" >/dev/null 2>&1 || true
            for _ in $(seq 1 40); do
                session_alive "quit-editor" || break
                sleep 0.05
            done
            quit_log="$(cat "$QUIT_LOG")"
            if [ -z "$quit_log" ] && ! session_alive "quit-editor" && \
               all_alive "ide-bystander" "plain-bystander"; then
                echo "PASS:bin/ide quit closes the Editor via <Cmd>qall!<CR> without spawning a second ide quit, and other sessions survive"
            else
                echo "FAIL:bin/ide quit Editor close:Expected no ide calls from the Editor (got: ${quit_log:-none}), quit-editor gone, and both bystanders alive"
            fi

            wait_for_nvim_socket "$SELF_SOCK" 200 1 || true
            run_with_timeout 10 nvim --headless --server "$SELF_SOCK" --remote-send "<C-\\><C-n>:Q<CR>" </dev/null >/dev/null 2>&1 || true
            for _ in $(seq 1 60); do
                session_alive "quit-self" || break
                sleep 0.05
            done
            sleep 0.05
            self_log="$(cat "$SELF_LOG")"
            if [ "$self_log" = "quit quit-self" ] && ! session_alive "quit-self" && \
               all_alive "ide-bystander" "plain-bystander"; then
                echo "PASS:Quitting from inside the Editor (:Q, :Quit, <leader>q, <M-q>) runs exactly one ide quit naming its own session, which outlives the Editor it closes and kills only that session"
            else
                echo "FAIL:Editor-initiated ide quit:Expected exactly one 'quit quit-self' call (got: ${self_log:-none}), quit-self gone, and both bystanders alive; sessions now: $(tmux list-sessions -F '#{session_name}' 2>/dev/null | tr '\n' ' ')"
            fi

            wait "$PID_ARGS_NVIM" 2>/dev/null || true
            for _ in $(seq 1 50); do
                [ "$(wc -l < "$ARGS_LOG" | tr -d ' ')" -ge 10 ] && break
                sleep 0.05
            done
            args_log="$(LC_ALL=C sort "$ARGS_LOG")"
            args_expected="$(printf '%s\n' "_internal park editor args-sess" "_internal swap left args-sess" "_internal toggle args-sess" "cd $ARGS_DIR args-sess" "quit" "quit" "quit --force args-sess" "quit --force target-a target-b" "quit args-sess" "quit target-a target-b" | LC_ALL=C sort)"
            popup_cmd="$(cat "$TEMP_HOME/popup_cmd.log" 2>/dev/null || true)"
            if [ "$args_log" = "$args_expected" ] && \
               [[ "$popup_cmd" == "tmux|if-shell|-t|%42|-F|#{e|>=:#{client_width},108}|"* ]] && \
               grep -Fq -- "-E -w 108 -h 34" <<< "$popup_cmd" && \
               grep -Fq -- "-E -w 100% -h 100%" <<< "$popup_cmd" && \
               grep -Fq -- "'$ARGS_HOME/space home/.local/bin/ide' keys" <<< "$popup_cmd"; then
                echo "PASS:The Editor names its own session in every ide call (quit [--force] NAME, cd DIR NAME, _internal toggle NAME, _internal park editor NAME, _internal swap DIR NAME), passes -t \$TMUX_PANE and shell-escaped path in open_ide_keys_popup, and omits session when \$IDE_SESSION is empty"
            else
                echo "FAIL:Editor ide call arguments:Expected: $(tr '\n' '|' <<< "$args_expected") got: $(tr '\n' '|' <<< "$args_log") popup=$popup_cmd"
            fi
        else
            echo "SKIP:bin/ide quit Editor close and call arguments|nvim not installed on runner|nvim"
        fi

        # Untargeted quits look up the caller's own pane (or a run-shell job's session id, with or without leading $) exactly, and only act on ide sessions
        tmux new-session -d -s "gone-sess" -x 120 -y 40
        tmux set-option -t "=gone-sess:" @ide_session "gone-sess"
        gone_pane="$(pane_of "gone-sess")"
        gone_env="$(tmux_env_of "gone-sess")"
        tmux kill-session -t "=gone-sess"
        for s in recent-sess auto-pane auto-job auto-job-dollar; do
            tmux new-session -d -s "$s" -x 120 -y 40
            tmux set-option -t "=$s:" @ide_session "$s"
        done
        env TMUX="$gone_env" TMUX_PANE="$gone_pane" "$SCRIPT_DIR/bin/ide" quit --force >/dev/null 2>&1 || true
        gone_ok=0
        all_alive plain-bystander ide-bystander recent-sess auto-pane auto-job auto-job-dollar && gone_ok=1
        env TMUX="$(tmux_env_of plain-bystander)" TMUX_PANE="$(pane_of plain-bystander)" "$SCRIPT_DIR/bin/ide" quit --force >/dev/null 2>&1 || true
        IFS=, read -r recent_sock _ recent_id <<< "$(tmux_env_of recent-sess)"
        env TMUX="$recent_sock,1,$recent_id" TMUX_PANE="$(pane_of recent-sess)" "$SCRIPT_DIR/bin/ide" quit --force >/dev/null 2>&1 || true
        env TMUX="$(tmux_env_of auto-pane)" TMUX_PANE="$(pane_of auto-pane)" "$SCRIPT_DIR/bin/ide" quit --force >/dev/null 2>&1 || true
        env -u TMUX_PANE TMUX="$(tmux_env_of auto-job)" "$SCRIPT_DIR/bin/ide" quit --force >/dev/null 2>&1 || true
        env -u TMUX_PANE TMUX="$(tmux display-message -p -t "=auto-job-dollar:" '#{socket_path},#{pid},#{session_id}' 2>/dev/null || true)" "$SCRIPT_DIR/bin/ide" quit --force >/dev/null 2>&1 || true
        if [ "$gone_ok" = "1" ] && all_alive plain-bystander ide-bystander recent-sess && \
           ! session_alive "auto-pane" && ! session_alive "auto-job" && ! session_alive "auto-job-dollar"; then
            echo "PASS:Untargeted bin/ide quit never guesses: from a pane whose session is gone, a plain tmux session, or a replaced server it quits nothing, and from an ide pane or run-shell job (with or without \$ session_id prefix) it quits exactly that session"
        else
            echo "FAIL:bin/ide untargeted quit:Expected nothing quit from a gone pane (ok=$gone_ok), plain-bystander/ide-bystander/recent-sess alive, auto-pane/auto-job/auto-job-dollar quit; sessions now: $(tmux list-sessions -F '#{session_name}' 2>/dev/null | tr '\n' ' ')"
        fi

        # Exact session names
        for s in foobar ai-foobar foo api-gateway; do
            tmux new-session -d -s "$s" -x 120 -y 40
        done
        "$SCRIPT_DIR/bin/ide" quit --force "foo" >/dev/null 2>&1 || true
        "$SCRIPT_DIR/bin/ide" quit --force "foo" >/dev/null 2>&1 || true
        "$SCRIPT_DIR/bin/ide" _internal toggle "foo" >/dev/null 2>&1 || true
        mkdir -p "$TEMP_HOME/api"
        env -u IDE_AI_CLI XDG_RUNTIME_DIR="$QUIT_TMPDIR" "$SCRIPT_DIR/bin/ide" --2pane --detach "$TEMP_HOME/api" >/dev/null 2>&1 || true
        foobar_panes="$(tmux list-panes -s -t "=foobar:" 2>/dev/null | wc -l | tr -d ' ' || true)"
        gateway_panes="$(tmux list-panes -s -t "=api-gateway:" 2>/dev/null | wc -l | tr -d ' ' || true)"
        if ! session_alive "foo" && all_alive foobar ai-foobar api api-gateway && \
           [ "$foobar_panes" = "1" ] && [ "$gateway_panes" = "1" ]; then
            echo "PASS:bin/ide targets tmux sessions by exact name (=NAME): no prefix matches when killing, toggling, or launching sessions"
        else
            echo "FAIL:bin/ide exact session names:Expected foo gone and foobar (1 pane), ai-foobar, api, api-gateway (1 pane) alive; got foobar_panes=$foobar_panes gateway_panes=$gateway_panes sessions: $(tmux list-sessions -F '#{session_name}' 2>/dev/null | tr '\n' ' ')"
        fi
        "$SCRIPT_DIR/bin/ide" quit --force "api" >/dev/null 2>&1 || true

        # Multi-session quit & quit --force (1 or more session names, including self + sibling ordering)
        for s in multi-a multi-b multi-c multi-self; do
            tmux new-session -d -s "$s" -x 120 -y 40
            tmux set-option -t "=$s:" @ide_session "$s"
        done
        "$SCRIPT_DIR/bin/ide" quit "multi-a" "multi-b" >/dev/null 2>&1 || true
        multi_quit_ok=0
        if ! session_alive "multi-a" && ! session_alive "multi-b" && all_alive "multi-c" "multi-self"; then
            multi_quit_ok=1
        fi
        multi_kill_out="$(env TMUX="$(tmux_env_of multi-self)" TMUX_PANE="$(pane_of multi-self)" "$SCRIPT_DIR/bin/ide" quit --force "multi-self" "multi-c" "multi-self" 2>&1 || true)"
        if [ "$multi_quit_ok" = "1" ] && ! session_alive "multi-self" && ! session_alive "multi-c" && \
           grep -Fq "Terminated IDE session: multi-self" <<< "$multi_kill_out" && \
           grep -Fq "Terminated IDE session: multi-c" <<< "$multi_kill_out"; then
            echo "PASS:bin/ide quit and quit --force accept 1 or more session names, deduplicate targets, and terminate sibling sessions before the caller's own session"
        else
            echo "FAIL:bin/ide multi-session quit:Expected multi-a/multi-b/multi-c/multi-self terminated cleanly (quit_ok=$multi_quit_ok), got out='$multi_kill_out' sessions='$(tmux list-sessions -F '#{session_name}' 2>/dev/null | tr '\n' ' ')'"
        fi
        TMUX="" TMUX_PANE="" tmux -S "$QUIT_TMPDIR/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
    ) > "$QUIT_WS_OUT" &
    PID_QUIT_WS=$!

    # Sub-suite C: Mouse resizing & Ctrl/Alt+LeftClick link opening (on $MOUSE_TMPDIR)
    (
        if command -v python3 >/dev/null 2>&1; then
            MOUSE_HOME="$TEMP_HOME/mouse_home"
            IDE_WS_MOUSE="$MOUSE_HOME/ws_mouse"
            MOUSE_CLICK_LOG="$MOUSE_HOME/mouse_click.log"
            mkdir -p "$IDE_WS_MOUSE" "$MOUSE_HOME/.local/bin"
            printf '#!/usr/bin/env bash\n"%s" "$@"\nrc=$?\nif [ "${1:-}" = "_internal" ] && [ "${2:-}" = "open-link" ]; then shift; shift; printf "argc=%%s 1=<%%s> 2=<%%s> 3=<%%s> 4=<%%s>\\n" "$#" "${1:-}" "${2:-}" "${3:-}" "${4:-}" >> %q; fi\nexit "$rc"\n' \
                "$SCRIPT_DIR/bin/ide" "$MOUSE_CLICK_LOG" > "$MOUSE_HOME/.local/bin/ide"
            chmod +x "$MOUSE_HOME/.local/bin/ide"
            : > "$MOUSE_CLICK_LOG"
            mouse_out="$(
                export TMUX_TMPDIR="$MOUSE_TMPDIR"
                export XDG_RUNTIME_DIR="$MOUSE_TMPDIR"
                export HOME="$MOUSE_HOME"
                tmux -f "$SCRIPT_DIR/dotfiles/.tmux.conf" new-session -d -s mouse-holder -x 120 -y 40
                env -u IDE_AI_CLI "$SCRIPT_DIR/bin/ide" --detach "$IDE_WS_MOUSE" >/dev/null 2>&1
                echo "binding=$(tmux list-keys -T root MouseDrag1Border 2>&1)"
                echo "md1=$(tmux list-keys -T root MouseDown1Pane 2>&1)"
                echo "md8=$(tmux list-keys -T root MouseDown8Pane 2>&1)"
                echo "md9=$(tmux list-keys -T root MouseDown9Pane 2>&1)"
                echo "wheel_status=$(tmux list-keys -T root | grep -E 'Wheel(Up|Down)Status' || echo none)"
                python3 - "$SCRIPT_DIR/bin/ide" "ws_mouse" "$MOUSE_CLICK_LOG" 2>&1 <<'PY'
import fcntl, os, select, struct, subprocess, sys, termios, threading, time

ide, sess, click_log = sys.argv[1], sys.argv[2], sys.argv[3]

def tmux(*args):
    return subprocess.run(["tmux", *args], capture_output=True, text=True).stdout.strip()

panes = [tmux("show-options", "-qv", "-t", f"={sess}:", o) for o in ("@ide_ai_pane", "@ide_editor_pane", "@ide_term_pane")]

def sizes():
    fmt = "#{pane_left} #{pane_top} #{pane_width} #{pane_height}"
    return [tuple(int(v) for v in tmux("display-message", "-p", "-t", p, fmt).split()) for p in panes]

# A 120x41 terminal: the top status bar plus 40 pane rows
master, slave = os.openpty()
fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 41, 120, 0, 0))

def controlling_tty():
    os.setsid()
    fcntl.ioctl(0, termios.TIOCSCTTY, 0)

client = subprocess.Popen(["tmux", "attach-session", "-t", f"={sess}"], stdin=slave, stdout=slave, stderr=slave,
                          preexec_fn=controlling_tty, env=dict(os.environ, TERM="xterm-256color"))
os.close(slave)
attached = True
outer_bytes = bytearray()

def drain():
    while attached:
        if select.select([master], [], [], 0.05)[0]:
            try:
                outer_bytes.extend(os.read(master, 65536))
            except OSError:
                return

threading.Thread(target=drain, daemon=True).start()
for _ in range(50):
    if tmux("display-message", "-p", "-t", panes[0], "#{window_width}x#{window_height}") == "120x40":
        break
    time.sleep(0.05)

def send(seq):
    os.write(master, seq.encode())
    time.sleep(0.05)

def drag(x0, y0, x1, y1):
    send(f"\x1b[<0;{x0 + 1};{y0 + 2}M")
    send(f"\x1b[<32;{(x0 + x1) // 2 + 1};{(y0 + y1) // 2 + 2}M")
    send(f"\x1b[<32;{x1 + 1};{y1 + 2}M")
    send(f"\x1b[<0;{x1 + 1};{y1 + 2}m")

before = sizes()
(al, at, aw, ah), (el, et, ew, eh), (sl, st, sw, sh) = before
drag(al + aw, at + 3, al + aw - 10, at + 3)
drag(2, st - 1, 2, st - 6)
dragged = sizes()
drag_ok = dragged[0][2] == aw - 10 and dragged[1][2] == ew + 10 and dragged[2][3] == sh + 5
for args in (
    ["_internal", "toggle", sess],
    ["_internal", "show", "term", sess],
    ["_internal", "show", "term", sess],
    ["_internal", "toggle", sess],
    ["_internal", "park", "editor", sess],
    ["_internal", "park", "editor", sess],
    ["_internal", "park", "term", sess],
    ["_internal", "park", "term", sess],
):
    subprocess.run([ide, *args], capture_output=True)
tmux("resize-pane", "-Z", "-t", panes[1])
tmux("resize-pane", "-Z", "-t", panes[1])
kept = sizes()

outer_bytes.clear()
tmux("respawn-pane", "-k", "-t", panes[0], "printf '\\033[2J\\033[H\\033]8;;file:///tmp/osc8_target.lua#L42\\033\\\\OSC8LINK\\033]8;;\\033\\\\\\nPLAINWORD.lua:7\\n'; sleep 30")
time.sleep(0.3)
send("\x1b[<16;2;2M\x1b[<16;2;2m")
for _ in range(30):
    if os.path.exists(click_log) and open(click_log).read().count("\n") >= 1:
        break
    time.sleep(0.05)
time.sleep(0.4)
send("\x1b[<16;2;3M\x1b[<16;2;3m")
for _ in range(30):
    if os.path.exists(click_log) and open(click_log).read().count("\n") >= 2:
        break
    time.sleep(0.05)
time.sleep(0.4)
send("\x1b[<8;2;2M\x1b[<8;2;2m")
for _ in range(30):
    if os.path.exists(click_log) and open(click_log).read().count("\n") >= 3:
        break
    time.sleep(0.05)

# Park Shell pane so _ide_park_term exists as a hidden window, then verify WheelUpStatus / WheelDownStatus on row 1 never cycle windows
subprocess.run([ide, "_internal", "park", "term", sess], capture_output=True)
status_wheel_wins = set()
for copy_flag in (False, True):
    if copy_flag:
        tmux("copy-mode", "-t", panes[0])
    for btn in (64, 65):
        for sx in (2, 25, 70, 118):
            os.write(master, f"\x1b[<{btn};{sx};1M".encode())
            time.sleep(0.02)
            status_wheel_wins.add(tmux("display-message", "-p", "-t", f"={sess}:", "#{window_name}"))
    if copy_flag:
        tmux("send-keys", "-t", panes[0], "-X", "cancel")
subprocess.run([ide, "_internal", "park", "term", sess], capture_output=True)
status_wheel_ok = (status_wheel_wins == {"ide"})

attached = False
client.terminate()
outer_osc8 = "passed" if b"\x1b]8;" in outer_bytes else "missing"
print(f"drag={'ok' if drag_ok else before + dragged} kept={'ok' if kept == dragged else kept} outer_osc8={outer_osc8} status_wheel={'ok' if status_wheel_ok else sorted(status_wheel_wins)}")
PY
            )" || true
            TMUX="" TMUX_PANE="" tmux -S "$MOUSE_TMPDIR/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
            mouse_click_logged="$(cat "$MOUSE_CLICK_LOG" 2>/dev/null || true)"
            if grep -q '^binding=.*MouseDrag1Border resize-pane -M' <<< "$mouse_out" && \
               grep -q '^md1=.*MouseDown1Pane select-pane -t = \\; send-keys -M' <<< "$mouse_out" && \
               grep -q '^md8=.*MouseDown8Pane.*send-keys C-o' <<< "$mouse_out" && \
               grep -q '^md9=.*MouseDown9Pane.*send-keys C-i' <<< "$mouse_out" && \
               grep -q '^wheel_status=none$' <<< "$mouse_out" && \
               grep -q '^drag=ok kept=ok outer_osc8=passed status_wheel=ok$' <<< "$mouse_out" && \
               [ "$(grep -Fc "argc=4 1=<--href=file:///tmp/osc8_target.lua#L42> 2=<--word=OSC8LINK> 3=<--cwd=$IDE_WS_MOUSE> 4=<--session=ws_mouse>" <<< "$mouse_click_logged")" -ge 2 ] && \
               grep -Fq "argc=4 1=<--href=> 2=<--word=PLAINWORD.lua:7> 3=<--cwd=$IDE_WS_MOUSE> 4=<--session=ws_mouse>" <<< "$mouse_click_logged"; then
                echo "PASS:tmux resizes IDE panes by mouse (preserving dragged sizes across focus switches, parking/unparking, and zoom), unbinds WheelUpStatus/WheelDownStatus so top-bar wheel overscroll never enters _ide_park_* windows, pins native MouseDown1Pane, binds MouseDown8Pane/MouseDown9Pane (Mouse4/Mouse5) to Editor jumplist C-o/C-i, passes OSC 8 through to the outer terminal, and routes Ctrl+LeftClick (C-MouseDown1Pane) and Alt+LeftClick (M-MouseDown1Pane) for OSC 8 hyperlinks and plain-text file:line tokens"
            else
                echo "FAIL:tmux mouse border resize & Ctrl/Alt+LeftClick:Expected MouseDrag1Border resize-pane -M, WheelUpStatus/WheelDownStatus unbound, status_wheel=ok, MouseDown1Pane select-pane -t = \\; send-keys -M, MouseDown8Pane/9Pane C-o/C-i, drag=ok kept=ok outer_osc8=passed, and C-MouseDown1Pane + M-MouseDown1Pane for OSC8LINK + PLAINWORD.lua:7; got out=${mouse_out//$'\n'/ | } click=${mouse_click_logged//$'\n'/ | }"
            fi
        fi
    ) > "$MOUSE_WS_OUT" &
    PID_MOUSE_WS=$!

    if ! wait "$PID_MAIN_WS"; then
        fail "bin/ide main workspace subshell" "Main workspace test subshell exited with non-zero status"
    fi
    if ! wait "$PID_QUIT_WS"; then
        fail "bin/ide quit workspace subshell" "Quit workspace test subshell exited with non-zero status"
    fi
    if ! wait "$PID_MOUSE_WS"; then
        fail "bin/ide mouse workspace subshell" "Mouse workspace test subshell exited with non-zero status"
    fi
    parse_subshell_results < "$MAIN_WS_OUT"
    parse_subshell_results < "$QUIT_WS_OUT"
    parse_subshell_results < "$MOUSE_WS_OUT"

    export PATH="$OLD_TMUX_PATH"
    if [ -n "$OLD_TMUX_SHELL" ]; then
        export SHELL="$OLD_TMUX_SHELL"
    fi
    if [ -n "$OLD_HAS_NVIM_TS_SKIP" ]; then
        export NVIM_TS_SKIP_AUTO_INSTALL="$OLD_NVIM_TS_SKIP"
    else
        unset NVIM_TS_SKIP_AUTO_INSTALL
    fi
    TMUX="" TMUX_PANE="" tmux -S "$TMUX_TEST_TMPDIR/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
    TMUX="" TMUX_PANE="" tmux -S "$QUIT_TMPDIR/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
    TMUX="" TMUX_PANE="" tmux -S "$MOUSE_TMPDIR/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
    rm -rf "$TMUX_TEST_TMPDIR" "$QUIT_TMPDIR" "$MOUSE_TMPDIR" "$IDE_AI_STUB_DIR"
    TMUX_TEST_TMPDIR=""
    QUIT_TMPDIR=""
    MOUSE_TMPDIR=""
else
    skip "bin/ide tmux orchestration, open-link, quit, and mouse resize suites" "tmux not installed" "tmux"
fi

# Test 7: bin/update-system CLI validation & cross-platform dry-run orchestration
echo -e "\n[7/8] Testing bin/update-system maintenance orchestrator..."
UPDATE_HELP="$("$SCRIPT_DIR/bin/update-system" --help)"
if grep -q -- '--dry-run' <<< "$UPDATE_HELP" && \
   grep -q -- '--system-only' <<< "$UPDATE_HELP" && \
   grep -q -- '--skip' <<< "$UPDATE_HELP" && \
   grep -q -- '--macos-system' <<< "$UPDATE_HELP" && \
   grep -q -- '--interactive' <<< "$UPDATE_HELP" && \
   grep -q -- '--all' <<< "$UPDATE_HELP" && \
   ! grep -q -- '--with-dev' <<< "$UPDATE_HELP" && \
   ! grep -q -- '--skip-snaps' <<< "$UPDATE_HELP"; then
    pass "bin/update-system --help displays consolidated 8-flag usage and workflows"
else
    fail "bin/update-system --help" "Expected consolidated options in bin/update-system --help output"
fi

assert_cmd_fails "bin/update-system rejects unknown CLI flags" "$SCRIPT_DIR/bin/update-system" --unrecognized-flag
assert_cmd_fails "bin/update-system rejects retired --with-dev flag" "$SCRIPT_DIR/bin/update-system" --with-dev
assert_cmd_fails "bin/update-system rejects retired --yes flag" "$SCRIPT_DIR/bin/update-system" --yes
assert_cmd_fails "bin/update-system rejects invalid --skip target" "$SCRIPT_DIR/bin/update-system" --skip bogus
assert_cmd_fails "bin/update-system rejects --os without argument" "$SCRIPT_DIR/bin/update-system" --os
assert_cmd_fails "bin/update-system rejects unsupported operating system families" "$SCRIPT_DIR/bin/update-system" --os solaris

# Verify bin/update-system resolves shared lib/*.sh cleanly when invoked via a ~/.local/bin symlink
UPDATE_SYM_DIR="$(make_sandbox_dir)"
ln -s "$SCRIPT_DIR/bin/update-system" "$UPDATE_SYM_DIR/update-system"
if sym_upd_out="$("$UPDATE_SYM_DIR/update-system" --os ubuntu --system-only --dry-run 2>&1)" && \
   grep -Fq "apt-get update" <<< "$sym_upd_out"; then
    pass "bin/update-system resolves shared lib/*.sh helpers cleanly across ~/.local/bin symlinks"
else
    fail "bin/update-system symlink resolution" "Failed to invoke update-system via symlink: ${sym_upd_out:-}"
fi

# Test Ubuntu dry-run plan
UBUNTU_OUT="$("$SCRIPT_DIR/bin/update-system" --os ubuntu --dry-run)"
if grep -Fq "apt-get update" <<< "$UBUNTU_OUT" && \
   grep -Fq "apt-get upgrade -y" <<< "$UBUNTU_OUT" && \
   grep -Fq "apt-get autoremove -y" <<< "$UBUNTU_OUT" && \
   grep -Fq "apt-get autoclean" <<< "$UBUNTU_OUT" && \
   grep -Fq "snap refresh" <<< "$UBUNTU_OUT" && \
   grep -Fq "flatpak update -y" <<< "$UBUNTU_OUT"; then
    pass "bin/update-system --os ubuntu --dry-run dispatches apt update, upgrade -y, autoremove, autoclean, snap refresh, and flatpak update"
else
    fail "bin/update-system ubuntu dry-run" "Missing expected Ubuntu update commands"
fi

# Test Fedora dry-run plan
FEDORA_OUT="$("$SCRIPT_DIR/bin/update-system" --os fedora --dry-run)"
if grep -Fq "dnf upgrade --refresh -y" <<< "$FEDORA_OUT" && \
   grep -Fq "dnf autoremove -y" <<< "$FEDORA_OUT" && \
   grep -Fq "dnf clean packages -y" <<< "$FEDORA_OUT"; then
    pass "bin/update-system --os fedora --dry-run dispatches dnf upgrade --refresh, autoremove, and package cleanup"
else
    fail "bin/update-system fedora dry-run" "Missing expected Fedora dnf update commands"
fi

# Test macOS dry-run plan
MACOS_OUT="$("$SCRIPT_DIR/bin/update-system" --os macos --dry-run)"
if grep -Fq "brew update" <<< "$MACOS_OUT" && \
   grep -Fq "brew upgrade" <<< "$MACOS_OUT" && \
   grep -Fq "brew cleanup -s" <<< "$MACOS_OUT" && \
   grep -Fq "brew autoremove" <<< "$MACOS_OUT" && \
   grep -Fq "mas upgrade" <<< "$MACOS_OUT" && \
   ! grep -Fq "sudo brew" <<< "$MACOS_OUT" && \
   ! grep -Fq "snap refresh" <<< "$MACOS_OUT"; then
    pass "bin/update-system --os macos --dry-run dispatches user-space brew commands and mas upgrade without sudo brew or snap"
else
    fail "bin/update-system macos dry-run" "Missing expected macOS update commands or found privileged brew"
fi

# Test Arch Linux dry-run plan
ARCH_OUT="$("$SCRIPT_DIR/bin/update-system" --os arch --dry-run)"
if grep -Fq "pacman -Syu --noconfirm" <<< "$ARCH_OUT" && \
   grep -Fq "pacman -Sc --noconfirm" <<< "$ARCH_OUT"; then
    pass "bin/update-system --os arch --dry-run dispatches pacman -Syu and cache cleanup"
else
    fail "bin/update-system arch dry-run" "Missing expected Arch pacman update commands"
fi

# Test component toggles (--system-only, --skip snaps/flatpak/cleanup, --all, -i)
SYS_ONLY_OUT="$("$SCRIPT_DIR/bin/update-system" --os ubuntu --system-only --dry-run)"
if ! grep -Fq "snap refresh" <<< "$SYS_ONLY_OUT" && ! grep -Fq "flatpak update" <<< "$SYS_ONLY_OUT"; then
    pass "bin/update-system --system-only cleanly skips Snaps and Flatpaks"
else
    fail "bin/update-system --system-only" "Found snap or flatpak commands in system-only mode"
fi

SKIP_SNAPS_OUT="$("$SCRIPT_DIR/bin/update-system" --os ubuntu --skip snaps --dry-run)"
if ! grep -Fq "snap refresh" <<< "$SKIP_SNAPS_OUT" && grep -Fq "flatpak update -y" <<< "$SKIP_SNAPS_OUT"; then
    pass "bin/update-system --skip snaps selectively skips snap refresh while maintaining flatpak"
else
    fail "bin/update-system --skip snaps" "Failed to selectively skip snap"
fi

SKIP_FLATPAK_OUT="$("$SCRIPT_DIR/bin/update-system" --os ubuntu --skip=flatpak --dry-run)"
if grep -Fq "snap refresh" <<< "$SKIP_FLATPAK_OUT" && ! grep -Fq "flatpak update" <<< "$SKIP_FLATPAK_OUT"; then
    pass "bin/update-system --skip=flatpak selectively skips flatpak updates while maintaining snap"
else
    fail "bin/update-system --skip=flatpak" "Failed to selectively skip flatpak"
fi

TEMP_OMZ_DEV_HOME="$(mktemp -d)"
mkdir -p "$TEMP_OMZ_DEV_HOME/.oh-my-zsh/tools" \
         "$TEMP_OMZ_DEV_HOME/.oh-my-zsh/custom/plugins/zsh-autosuggestions/.git" \
         "$TEMP_OMZ_DEV_HOME/.oh-my-zsh/custom/plugins/gitfile-plugin" \
         "$TEMP_OMZ_DEV_HOME/.oh-my-zsh/custom/themes/powerlevel10k/.git" \
         "$TEMP_OMZ_DEV_HOME/.oh-my-zsh/custom/plugins/local-non-git"
printf 'gitdir: /tmp/mock-gitdir\n' > "$TEMP_OMZ_DEV_HOME/.oh-my-zsh/custom/plugins/gitfile-plugin/.git"
touch "$TEMP_OMZ_DEV_HOME/.oh-my-zsh/tools/upgrade.sh"
DEV_OUT="$(env -u ZSH -u ZSH_CUSTOM -u XDG_CONFIG_HOME -u HOME_SETTINGS_UPDATE_LOCK HOME="$TEMP_OMZ_DEV_HOME" "$SCRIPT_DIR/bin/update-system" --os ubuntu --all --dry-run)"
if grep -Fq "mise plugins update" <<< "$DEV_OUT" && \
   grep -Fq "mise upgrade" <<< "$DEV_OUT" && \
   grep -Fq "rustup update" <<< "$DEV_OUT" && \
   grep -Fq "upgrade.sh" <<< "$DEV_OUT" && \
   grep -Fq "zsh-autosuggestions pull --ff-only" <<< "$DEV_OUT" && \
   grep -Fq "gitfile-plugin pull --ff-only" <<< "$DEV_OUT" && \
   grep -Fq "powerlevel10k pull --ff-only" <<< "$DEV_OUT" && \
   ! grep -Fq "local-non-git" <<< "$DEV_OUT"; then
    pass "bin/update-system --all dispatches Mise, Rustup, Oh-My-Zsh, and custom Git (.git dir and gitfile) plugin/theme updates"
else
    fail "bin/update-system --all" "Missing expected developer toolchain or custom Zsh plugin/theme commands: $DEV_OUT"
fi

mkdir -p "$TEMP_OMZ_DEV_HOME/.config/mise"
ln -sfn "$SCRIPT_DIR/mise.lock" "$TEMP_OMZ_DEV_HOME/.config/mise/mise.lock"
LOCK_SKIP_OUT="$(env -u ZSH -u ZSH_CUSTOM -u XDG_CONFIG_HOME -u HOME_SETTINGS_UPDATE_LOCK HOME="$TEMP_OMZ_DEV_HOME" "$SCRIPT_DIR/bin/update-system" --os ubuntu --all --dry-run 2>&1)"
LOCK_ALLOW_OUT="$(env -u ZSH -u ZSH_CUSTOM -u XDG_CONFIG_HOME HOME_SETTINGS_UPDATE_LOCK=1 HOME="$TEMP_OMZ_DEV_HOME" "$SCRIPT_DIR/bin/update-system" --os ubuntu --all --dry-run 2>&1)"
rm -rf "$TEMP_OMZ_DEV_HOME"
if grep -Fq "Skipping 'mise upgrade'" <<< "$LOCK_SKIP_OUT" && \
   ! grep -Fq "[DryRun] mise upgrade" <<< "$LOCK_SKIP_OUT" && \
   grep -Fq "[DryRun] mise upgrade" <<< "$LOCK_ALLOW_OUT"; then
    pass "bin/update-system --all skips mise upgrade for tracked mise.lock symlink unless HOME_SETTINGS_UPDATE_LOCK=1"
else
    fail "bin/update-system --all tracked mise.lock guard" "Unexpected dry-run output: skip=$LOCK_SKIP_OUT allow=$LOCK_ALLOW_OUT"
fi

TEMP_OMZ_LIVE="$(mktemp -d)"
mkdir -p "$TEMP_OMZ_LIVE/mock-bin" "$TEMP_OMZ_LIVE/custom/plugins"
printf '#!/usr/bin/env bash\nexit 0\n' > "$TEMP_OMZ_LIVE/mock-bin/brew"
printf '#!/usr/bin/env bash\nexit 0\n' > "$TEMP_OMZ_LIVE/mock-bin/mas"
chmod +x "$TEMP_OMZ_LIVE/mock-bin/brew" "$TEMP_OMZ_LIVE/mock-bin/mas"
git init -q "$TEMP_OMZ_LIVE/origin-repo"
git -C "$TEMP_OMZ_LIVE/origin-repo" config user.email "test@example.com"
git -C "$TEMP_OMZ_LIVE/origin-repo" config user.name "Test"
git -C "$TEMP_OMZ_LIVE/origin-repo" config commit.gpgsign false
printf 'v1\n' > "$TEMP_OMZ_LIVE/origin-repo/f.txt"
git -C "$TEMP_OMZ_LIVE/origin-repo" add f.txt
git -C "$TEMP_OMZ_LIVE/origin-repo" -c commit.gpgsign=false commit -q -m "c1"
git clone -q "$TEMP_OMZ_LIVE/origin-repo" "$TEMP_OMZ_LIVE/custom/plugins/pinned-plugin"
git -C "$TEMP_OMZ_LIVE/custom/plugins/pinned-plugin" checkout -q --detach HEAD
git clone -q "$TEMP_OMZ_LIVE/origin-repo" "$TEMP_OMZ_LIVE/custom/plugins/ff-plugin"
printf 'v2\n' > "$TEMP_OMZ_LIVE/origin-repo/f.txt"
git -C "$TEMP_OMZ_LIVE/origin-repo" -c commit.gpgsign=false commit -q -am "c2"
if LIVE_DEV_OUT="$(env -u ZSH -u XDG_CONFIG_HOME -u HOME_SETTINGS_UPDATE_LOCK PATH="$TEMP_OMZ_LIVE/mock-bin:/usr/bin:/bin" HOME="$TEMP_OMZ_LIVE" ZSH_CUSTOM="$TEMP_OMZ_LIVE/custom" "$SCRIPT_DIR/bin/update-system" --os macos --all 2>&1)" && \
   [ "$(cat "$TEMP_OMZ_LIVE/custom/plugins/ff-plugin/f.txt")" = "v2" ] && \
   grep -Fq "Skipped fast-forward update for pinned-plugin" <<< "$LIVE_DEV_OUT"; then
    pass "bin/update-system --all fast-forwards standalone ZSH_CUSTOM repos and warns without aborting on detached-HEAD plugins"
else
    fail "bin/update-system --all live custom pull" "Unexpected result: ${LIVE_DEV_OUT:-failed}"
fi
mkdir -p "$TEMP_OMZ_LIVE/.zsh/completions" \
         "$TEMP_OMZ_LIVE/.local/bin" \
         "$TEMP_OMZ_LIVE/.local/share/mise/shims" \
         "$TEMP_OMZ_LIVE/.local/share/elan/bin" \
         "$TEMP_OMZ_LIVE/sysroot/share/zsh/site-functions"
printf '#compdef cargo\n# refreshed sysroot cargo\n' > "$TEMP_OMZ_LIVE/sysroot/share/zsh/site-functions/_cargo"
cat << 'EOF' > "$TEMP_OMZ_LIVE/.local/share/mise/shims/delta"
#!/usr/bin/env bash
[ "${1:-}" = "--generate-completion" ] && [ "${2:-}" = "zsh" ] && printf '#compdef delta\n# refreshed delta\n'
EOF
cat << 'EOF' > "$TEMP_OMZ_LIVE/.local/bin/mise"
#!/usr/bin/env bash
if [ "${1:-}" = "completion" ] && [ "${2:-}" = "zsh" ]; then
    printf '#compdef mise\n# refreshed mise\n'
fi
exit 0
EOF
cat << 'EOF' > "$TEMP_OMZ_LIVE/.local/share/elan/bin/elan"
#!/usr/bin/env bash
if [ "${1:-}" = "completions" ] && [ "${2:-}" = "zsh" ]; then
    printf '#compdef elan\n# refreshed elan\n'
fi
exit 0
EOF
cat << 'EOF' > "$TEMP_OMZ_LIVE/.local/share/mise/shims/cargo"
#!/usr/bin/env bash
exit 0
EOF
cat << EOF > "$TEMP_OMZ_LIVE/.local/share/mise/shims/rustc"
#!/usr/bin/env bash
[ "\${1:-}" = "--print" ] && [ "\${2:-}" = "sysroot" ] && printf '%s\n' "$TEMP_OMZ_LIVE/sysroot"
EOF
chmod +x "$TEMP_OMZ_LIVE/.local/share/mise/shims/delta" \
         "$TEMP_OMZ_LIVE/.local/bin/mise" \
         "$TEMP_OMZ_LIVE/.local/share/elan/bin/elan" \
         "$TEMP_OMZ_LIVE/.local/share/mise/shims/cargo" \
         "$TEMP_OMZ_LIVE/.local/share/mise/shims/rustc"
if COMP_REFRESH_OUT="$(env -u ZSH -u ELAN_HOME -u XDG_CONFIG_HOME -u HOME_SETTINGS_UPDATE_LOCK PATH="$TEMP_OMZ_LIVE/mock-bin:/usr/bin:/bin" HOME="$TEMP_OMZ_LIVE" XDG_DATA_HOME="$TEMP_OMZ_LIVE/.local/share" ZSH_CUSTOM="$TEMP_OMZ_LIVE/none" "$SCRIPT_DIR/bin/update-system" --os macos --all 2>&1)" && \
   grep -Fq "refreshed delta" "$TEMP_OMZ_LIVE/.zsh/completions/_delta" && \
   grep -Fq "refreshed mise" "$TEMP_OMZ_LIVE/.zsh/completions/_mise" && \
   grep -Fq "refreshed elan" "$TEMP_OMZ_LIVE/.zsh/completions/_elan" && \
   grep -Fq "refreshed sysroot cargo" "$TEMP_OMZ_LIVE/.zsh/completions/_cargo"; then
    pass "bin/update-system --all discovers ~/.local/bin, mise/shims, and elan/bin and refreshes CLI tab completions (including rustc sysroot _cargo) in ~/.zsh/completions"
else
    fail "bin/update-system --all completion refresh" "Expected refreshed _delta, _mise, _elan, and _cargo in ~/.zsh/completions: ${COMP_REFRESH_OUT:-failed}"
fi
rm -rf "$TEMP_OMZ_LIVE"

NO_CLEANUP_OUT="$("$SCRIPT_DIR/bin/update-system" --os ubuntu --skip snaps,cleanup --dry-run)"
if ! grep -Fq "snap refresh" <<< "$NO_CLEANUP_OUT" && ! grep -Fq "autoremove" <<< "$NO_CLEANUP_OUT" && ! grep -Fq "autoclean" <<< "$NO_CLEANUP_OUT"; then
    pass "bin/update-system --skip snaps,cleanup skips combined comma-separated phases"
else
    fail "bin/update-system --skip snaps,cleanup" "Found snap refresh, autoremove, or autoclean in --skip snaps,cleanup mode"
fi

INTERACTIVE_OUT="$("$SCRIPT_DIR/bin/update-system" --os ubuntu -i --dry-run)"
if grep -Fq "apt-get upgrade" <<< "$INTERACTIVE_OUT" && ! grep -Fq "apt-get upgrade -y" <<< "$INTERACTIVE_OUT"; then
    pass "bin/update-system -i (--interactive) suppresses automatic -y flag for interactive confirmation"
else
    fail "bin/update-system -i" "Found automatic -y flag in interactive mode"
fi

# Test 8: bin/gnome-terminal-solarized dry-run and legacy profile UUID / font upgrade
echo -e "\n[8/8] Testing bin/gnome-terminal-solarized profile provisioning..."
GT_MOCK_DIR="$(mktemp -d)"
cat > "$GT_MOCK_DIR/dconf" <<'SH'
#!/usr/bin/env bash
echo "dconf $*" >> "${GT_MOCK_LOG:-/dev/null}"
if [ "${1:-}" = "read" ] && [ "${2:-}" = "/org/gnome/terminal/legacy/profiles:/list" ]; then
    echo "['11f5ebd6-faab-4bd3-8336-868a6b52ac0d', 'other-profile-uuid']"
elif [ "${1:-}" = "list" ] && [ "${2:-}" = "/org/gnome/terminal/legacy/profiles:/" ]; then
    printf ":other-profile-uuid/\n:321fa646-e6ab-45a1-88d8-00aa66d158d8/\n"
elif [ "${1:-}" = "read" ] && [[ "${2:-}" == *"/font" ]]; then
    echo "'MesloLGS NF 12'"
fi
exit 0
SH
cat > "$GT_MOCK_DIR/gsettings" <<'SH'
#!/usr/bin/env bash
echo "gsettings $*" >> "${GT_MOCK_LOG:-/dev/null}"
if [ "${1:-}" = "list-schemas" ]; then
    echo "org.gnome.Terminal.ProfilesList"
fi
exit 0
SH
chmod +x "$GT_MOCK_DIR/dconf" "$GT_MOCK_DIR/gsettings"
GT_DRY_OUT="$(PATH="$GT_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/gnome-terminal-solarized" --dry-run)"
if grep -Fq "Solarized Dark" <<< "$GT_DRY_OUT" && \
   grep -Fq "321fa646-e6ab-45a1-88d8-00aa66d158d8" <<< "$GT_DRY_OUT" && \
   grep -Fq "11f5ebd6-faab-4bd3-8336-868a6b52ac0d" <<< "$GT_DRY_OUT"; then
    pass "bin/gnome-terminal-solarized --dry-run outputs Solarized Dark profile UUID (321fa646-...) and legacy UUID cleanup (11f5ebd6-...)"
else
    fail "bin/gnome-terminal-solarized --dry-run" "Missing expected dry-run output: $GT_DRY_OUT"
fi

GT_MOCK_LOG="$GT_MOCK_DIR/gt.log" PATH="$GT_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/gnome-terminal-solarized" >/dev/null 2>&1
gt_logged="$(cat "$GT_MOCK_DIR/gt.log" 2>/dev/null || true)"
rm -rf "$GT_MOCK_DIR"
if grep -Fq "dconf reset -f /org/gnome/terminal/legacy/profiles:/:11f5ebd6-faab-4bd3-8336-868a6b52ac0d/" <<< "$gt_logged" && \
   grep -Fq "dconf write /org/gnome/terminal/legacy/profiles:/list ['other-profile-uuid', '321fa646-e6ab-45a1-88d8-00aa66d158d8']" <<< "$gt_logged" && \
   grep -Fq "dconf write /org/gnome/terminal/legacy/profiles:/:other-profile-uuid/font 'MesloLGS Nerd Font Mono 12'" <<< "$gt_logged"; then
    pass "bin/gnome-terminal-solarized purges legacy profile UUID (11f5ebd6-...) and upgrades legacy 'MesloLGS NF 12' font to 'MesloLGS Nerd Font Mono 12'"
else
    fail "bin/gnome-terminal-solarized mock provisioning" "Unexpected dconf/gsettings calls: $gt_logged"
fi

MAC_MOCK_DIR="$(mktemp -d)"
cat > "$MAC_MOCK_DIR/uname" <<'SH'
#!/usr/bin/env bash
echo "Darwin"
SH
cat > "$MAC_MOCK_DIR/defaults" <<'SH'
#!/usr/bin/env bash
exit 0
SH
chmod +x "$MAC_MOCK_DIR/uname" "$MAC_MOCK_DIR/defaults"
HOME="$MAC_MOCK_DIR" PATH="$MAC_MOCK_DIR:$PATH" "$SCRIPT_DIR/bin/macos-terminal-solarized" >/dev/null 2>&1
mac_plist_ok="$(python3 - "$MAC_MOCK_DIR/Library/Preferences/com.apple.Terminal.plist" <<'PY'
import plistlib, sys
with open(sys.argv[1], "rb") as f:
    prefs = plistlib.load(f)
prof = prefs.get("Window Settings", {}).get("Solarized Dark", {})
ok = (
    prefs.get("Default Window Settings") == "Solarized Dark"
    and prefs.get("Startup Window Settings") == "Solarized Dark"
    and prof.get("useOptionAsMetaKey") is True
)
print("OK" if ok else f"FAIL:{prefs}")
PY
)"
rm -rf "$MAC_MOCK_DIR"
if [ "$mac_plist_ok" = "OK" ]; then
    pass "bin/macos-terminal-solarized writes com.apple.Terminal.plist with Solarized Dark default/startup profile and useOptionAsMetaKey = True"
else
    fail "bin/macos-terminal-solarized mock Darwin provisioning" "Unexpected plist state: $mac_plist_ok"
fi

if gt_help="$("$SCRIPT_DIR/bin/gnome-terminal-solarized" --help 2>&1)" && \
   grep -Fq "Usage: gnome-terminal-solarized [OPTIONS]" <<< "$gt_help" && \
   grep -Fq -- "--dry-run" <<< "$gt_help" && \
   ! "$SCRIPT_DIR/bin/gnome-terminal-solarized" --invalid-flag >/dev/null 2>&1; then
    pass "bin/gnome-terminal-solarized supports -h/--help and rejects unknown options"
else
    fail "bin/gnome-terminal-solarized CLI flags" "Expected --help usage output and non-zero exit on --invalid-flag"
fi

if mt_help="$("$SCRIPT_DIR/bin/macos-terminal-solarized" --help 2>&1)" && \
   grep -Fq "Usage: macos-terminal-solarized [OPTIONS]" <<< "$mt_help" && \
   grep -Fq -- "--dry-run" <<< "$mt_help" && \
   ! "$SCRIPT_DIR/bin/macos-terminal-solarized" --invalid-flag >/dev/null 2>&1; then
    pass "bin/macos-terminal-solarized supports -h/--help and rejects unknown options"
else
    fail "bin/macos-terminal-solarized CLI flags" "Expected --help usage output and non-zero exit on --invalid-flag"
fi

if gp_help="$("$SCRIPT_DIR/bin/gen-passwd" --help 2>&1)" && \
   gp_short_help="$("$SCRIPT_DIR/bin/gen-passwd" -u --help 2>&1)" && \
   grep -Fq "Usage: gen-passwd [-u] [-l] [-n] [-s] [-h] [length]" <<< "$gp_help" && \
   grep -Fq "Usage: gen-passwd [-u] [-l] [-n] [-s] [-h] [length]" <<< "$gp_short_help" && \
   rus_help="$("$SCRIPT_DIR/bin/repeat-until-success" --help 2>&1)" && \
   rus_short_help="$("$SCRIPT_DIR/bin/repeat-until-success" -n 2 --help 2>&1)" && \
   grep -Fq "Usage: repeat-until-success [-n <attempts>] [-d <seconds>] [-t] [-h] <command> [args...]" <<< "$rus_help" && \
   grep -Fq "Usage: repeat-until-success [-n <attempts>] [-d <seconds>] [-t] [-h] <command> [args...]" <<< "$rus_short_help" && \
   sum_help="$("$SCRIPT_DIR/bin/sum" --help 2>&1)" && \
   sum_short_help="$("$SCRIPT_DIR/bin/sum" -a --help 2>&1)" && \
   grep -Fq "usage: sum [options]" <<< "$sum_help" && \
   grep -Fq "usage: sum [options]" <<< "$sum_short_help"; then
    pass "bin/gen-passwd, bin/repeat-until-success, and bin/sum support --help (both first and after short flags)"
else
    fail "bin utilities --help" "Expected --help usage output from gen-passwd, repeat-until-success, and sum"
fi


# Verify bin/ide PATH ordering keeps activated /mise/installs/ ahead of mise/shims while keeping mise/shims ahead of /usr/bin in both activated and unactivated shells (including trailing XDG_DATA_HOME slashes and custom MISE_DATA_DIR)
PATH_CAL_DIR="$TEMP_HOME/path-cal"
mkdir -p "$PATH_CAL_DIR/home" "$PATH_CAL_DIR/mise/installs/btop/1.0/bin" "$PATH_CAL_DIR/mise/installs/dummy/1.0/bin" "$PATH_CAL_DIR/xdg-data/mise/shims" "$PATH_CAL_DIR/ci-mise-data/shims" "$PATH_CAL_DIR/ci-mise-data/installs/btop/1.0/bin"
cat > "$PATH_CAL_DIR/mise/installs/btop/1.0/bin/btop" <<'SH'
#!/usr/bin/env bash
echo "DIRECT_INSTALL_BTOP"
SH
cat > "$PATH_CAL_DIR/xdg-data/mise/shims/btop" <<'SH'
#!/usr/bin/env bash
echo "SHIM_BTOP"
SH
cat > "$PATH_CAL_DIR/ci-mise-data/installs/btop/1.0/bin/btop" <<'SH'
#!/usr/bin/env bash
echo "CI_DIRECT_BTOP"
SH
cat > "$PATH_CAL_DIR/ci-mise-data/shims/btop" <<'SH'
#!/usr/bin/env bash
echo "CI_SHIM_BTOP"
SH
chmod +x "$PATH_CAL_DIR/mise/installs/btop/1.0/bin/btop" "$PATH_CAL_DIR/xdg-data/mise/shims/btop" "$PATH_CAL_DIR/ci-mise-data/installs/btop/1.0/bin/btop" "$PATH_CAL_DIR/ci-mise-data/shims/btop"
act_btop_out="$(MISE_DATA_DIR="" HOME="$PATH_CAL_DIR/home" XDG_DATA_HOME="$PATH_CAL_DIR/xdg-data/" PATH="$PATH_CAL_DIR/xdg-data/mise/shims:$PATH_CAL_DIR/mise/installs/btop/1.0/bin:/usr/bin:/bin" "$SCRIPT_DIR/bin/ide" monitor 2>&1)"
act_shim_before_sys_out="$(MISE_DATA_DIR="" HOME="$PATH_CAL_DIR/home" XDG_DATA_HOME="$PATH_CAL_DIR/xdg-data" PATH="$PATH_CAL_DIR/mise/installs/dummy/1.0/bin:/usr/bin:/bin" "$SCRIPT_DIR/bin/ide" monitor 2>&1)"
unact_btop_out="$(MISE_DATA_DIR="" HOME="$PATH_CAL_DIR/home" XDG_DATA_HOME="$PATH_CAL_DIR/xdg-data" PATH="/usr/bin:/bin" "$SCRIPT_DIR/bin/ide" monitor 2>&1)"
ci_data_btop_out="$(MISE_DATA_DIR="$PATH_CAL_DIR/ci-mise-data" HOME="$PATH_CAL_DIR/home" PATH="$PATH_CAL_DIR/ci-mise-data/shims:$PATH_CAL_DIR/ci-mise-data/installs/btop/1.0/bin:/usr/bin:/bin" "$SCRIPT_DIR/bin/ide" monitor 2>&1)"
if [ "$act_btop_out" = "DIRECT_INSTALL_BTOP" ] && [ "$act_shim_before_sys_out" = "SHIM_BTOP" ] && [ "$unact_btop_out" = "SHIM_BTOP" ] && [ "$ci_data_btop_out" = "CI_DIRECT_BTOP" ]; then
    pass "bin/ide keeps activated mise/installs ahead of mise/shims (across trailing XDG_DATA_HOME slashes and custom MISE_DATA_DIR) while keeping mise/shims ahead of /usr/bin in both activated and unactivated shells"
else
    fail "bin/ide PATH calibration" "Expected DIRECT_INSTALL_BTOP, SHIM_BTOP, SHIM_BTOP, and CI_DIRECT_BTOP, got '$act_btop_out', '$act_shim_before_sys_out', '$unact_btop_out', and '$ci_data_btop_out'"
fi
rm -rf "$PATH_CAL_DIR"

test_summary

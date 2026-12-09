package fleet

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/keys"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tmux"
)

type sortKey struct {
	t0, t1 int
	ts     float64
	isCur  int
	negAct int64
	negAtt int64
	negWin int64
	sess   string
}

func entrySortKey(e Entry) sortKey {
	if e.State == "ATTN" {
		sub := 1
		if e.NeedsAttn {
			sub = 0
		}
		ts := e.AttnTS
		if !e.NeedsAttn {
			ts = e.StateTS
			if ts <= 0 {
				ts = float64(e.Activity)
			}
		}
		return sortKey{t0: 0, t1: sub, ts: ts, sess: e.Sess}
	}
	if e.State == "DONE" && e.NeedsAttn {
		return sortKey{t0: 1, t1: 0, ts: e.AttnTS, sess: e.Sess}
	}
	isCur := 1
	if e.IsCurrent {
		isCur = 0
	}
	var t0, t1 int
	switch e.State {
	case "WORKING":
		t0, t1 = 2, 0
	case "QUOTA":
		t0, t1 = 2, 1
	case "SHELL":
		t0, t1 = 4, 0
	default:
		t0, t1 = 3, 0
	}
	return sortKey{
		t0:     t0,
		t1:     t1,
		isCur:  isCur,
		negAct: -e.Activity,
		negAtt: -e.LastAttached,
		negWin: -e.WindowActivity,
		sess:   e.Sess,
	}
}

func compareEntries(a, b Entry) int {
	ka, kb := entrySortKey(a), entrySortKey(b)
	if ka.t0 != kb.t0 {
		return cmpInt(ka.t0, kb.t0)
	}
	if ka.t1 != kb.t1 {
		return cmpInt(ka.t1, kb.t1)
	}
	if ka.ts != kb.ts {
		if ka.ts < kb.ts {
			return -1
		}
		return 1
	}
	if ka.isCur != kb.isCur {
		return cmpInt(ka.isCur, kb.isCur)
	}
	if ka.negAct != kb.negAct {
		return cmpInt64(ka.negAct, kb.negAct)
	}
	if ka.negAtt != kb.negAtt {
		return cmpInt64(ka.negAtt, kb.negAtt)
	}
	if ka.negWin != kb.negWin {
		return cmpInt64(ka.negWin, kb.negWin)
	}
	return strings.Compare(ka.sess, kb.sess)
}

// Columns holds computed column labels and terminal widths for a fleet table.
type Columns struct {
	StateLabels []string
	GitLabels   []string
	SessW       int
	CliW        int
	StateW      int
	GitW        int
}

// ComputeColumns computes aligned column labels and widths across entries.
func ComputeColumns(entries []Entry, minSessW, maxSessW, maxCliW, maxGitW int) Columns {
	stateLabels := make([]string, len(entries))
	gitLabels := make([]string, len(entries))
	sessW, cliW, stateW, gitW := minSessW, 5, 5, 6
	for i, e := range entries {
		stLbl := e.StateLabel
		if stLbl == "" {
			stLbl = e.State
		}
		stateLabels[i] = stLbl
		gitLbl := "-"
		if e.GitBranch != "-" {
			gitLbl = e.GitBranch
			if e.GitDirty {
				gitLbl += "*"
			}
		}
		gitLabels[i] = gitLbl
		sessW = max(sessW, constants.VisibleWidth(e.Sess))
		cliW = max(cliW, constants.VisibleWidth(e.AICLI))
		stateW = max(stateW, constants.VisibleWidth(stLbl))
		gitW = max(gitW, constants.VisibleWidth(gitLbl))
	}
	sessW = min(max(sessW, minSessW), maxSessW)
	cliW = min(max(cliW, 5), maxCliW)
	stateW = min(max(stateW, 5), 16)
	gitW = min(max(gitW, 6), maxGitW)
	return Columns{
		StateLabels: stateLabels,
		GitLabels:   gitLabels,
		SessW:       sessW,
		CliW:        cliW,
		StateW:      stateW,
		GitW:        gitW,
	}
}

// PrintList renders `ide list [--plain | --json]` to w matching Python parity.
func PrintList(tc *tmux.Client, w io.Writer, plain, jsonOut, isTTY bool) int {
	curSess := tc.CurrentIdeSession()
	if plain {
		for _, e := range Classify(tc, false, curSess) {
			_, _ = fmt.Fprintln(w, e.Sess)
		}
		return 0
	}
	entries := Classify(tc, true, curSess)
	if jsonOut {
		if entries == nil {
			entries = []Entry{}
		}
		raw, err := json.MarshalIndent(entries, "", "  ")
		if err != nil {
			return 1
		}
		_, _ = fmt.Fprintln(w, string(raw))
		return 0
	}
	if len(entries) == 0 {
		_, _ = fmt.Fprintln(w, "No active IDE sessions.")
		return 0
	}

	tier := theme.DetectColorTier()
	useColor := isTTY && tier != "nocolor"
	nf := constants.UseNerdFonts()
	curGlyph, attnGlyph := "*", "!"
	if nf {
		curGlyph, attnGlyph = "▸", "󰂚"
	}
	_, esc := theme.LoadActivePalette()

	ttyCols := 0
	if rawC, err := strconv.Atoi(strings.TrimSpace(os.Getenv("IDE_LIST_COLUMNS"))); err == nil && rawC > 0 {
		ttyCols = rawC
	} else if isTTY {
		ttyCols, _ = keys.TerminalSize()
		if ttyCols <= 0 {
			ttyCols = 120
		}
	}

	maxSessW, maxCLIW, maxGitW := 28, 12, 28
	if ttyCols > 0 && ttyCols < 90 {
		maxSessW, maxCLIW, maxGitW = 18, 10, 16
	} else if ttyCols >= 90 && ttyCols < 100 {
		maxSessW, maxCLIW, maxGitW = 22, 11, 20
	}

	cols := ComputeColumns(entries, 7, maxSessW, maxCLIW, maxGitW)
	sessW, cliW, stateW, gitW := cols.SessW, cols.CliW, cols.StateW, cols.GitW
	gitLabels := cols.GitLabels
	prefixCols := 2 + sessW + 2 + cliW + 2 + stateW + 2 + gitW + 2

	wsHdr := "WORKSPACE"
	if ttyCols > 0 {
		wsHdr = constants.TruncVisible("WORKSPACE", max(4, ttyCols-prefixCols), "…")
	}
	if useColor {
		_, _ = fmt.Fprintf(
			w, "  %s%-*s  %-*s  %-*s  %-*s  %s%s\n",
			esc["BASE01"], sessW, "SESSION", cliW, "AGENT", stateW, "STATE", gitW, "BRANCH", wsHdr, esc["RESET"],
		)
	} else {
		_, _ = fmt.Fprintf(
			w, "  %-*s  %-*s  %-*s  %-*s  %s\n",
			sessW, "SESSION", cliW, "AGENT", stateW, "STATE", gitW, "BRANCH", wsHdr,
		)
	}

	for i, e := range entries {
		gl := gitLabels[i]
		hasWTWarn := len(e.WorktreePeers) > 0
		extraSfx := 0
		if hasWTWarn {
			extraSfx = 2
		}
		sp := fitPath(e.ShortPath, ttyCols, prefixCols, extraSfx)
		sPad := constants.PadVisible(constants.TruncVisible(e.Sess, sessW, "…"), sessW)
		cPad := constants.PadVisible(constants.TruncVisible(e.AICLI, cliW, "…"), cliW)
		stPad := constants.PadVisible(constants.TruncVisible(e.StateLabel, stateW, "…"), stateW)
		gPad := constants.PadVisible(constants.TruncVisible(gl, gitW, "…"), gitW)
		if useColor {
			attnC := esc["ORANGE"]
			if e.State == "DONE" {
				attnC = esc["GREEN"]
			}
			marker := " "
			if e.IsCurrent {
				marker = esc["CYAN"] + curGlyph + esc["RESET"]
			} else if e.NeedsAttn {
				marker = attnC + attnGlyph + esc["RESET"]
			}
			cSess := esc["BLUE"]
			if e.IsCurrent {
				cSess = esc["BASE1"]
			} else if e.NeedsAttn {
				cSess = attnC
			}
			cState := theme.StateColor(e.State, esc)
			cGit := esc["BASE01"]
			if e.GitDirty {
				cGit = esc["YELLOW"]
			} else if gl != "-" {
				cGit = esc["GREEN"]
			}
			wtSfx := ""
			if hasWTWarn {
				wtSfx = " " + esc["YELLOW"] + "!" + esc["RESET"]
			}
			_, _ = fmt.Fprintf(w, "%s %s%s%s  %s%s%s  %s%s%s  %s%s%s  %s%s%s%s\n",
				marker, cSess, sPad, esc["RESET"], esc["BASE0"], cPad, esc["RESET"],
				cState, stPad, esc["RESET"], cGit, gPad, esc["RESET"], esc["BASE0"], sp, esc["RESET"], wtSfx)
		} else {
			marker := " "
			if e.IsCurrent {
				marker = "*"
			} else if e.NeedsAttn {
				marker = "!"
			}
			wtSfx := ""
			if hasWTWarn {
				wtSfx = " !"
			}
			_, _ = fmt.Fprintf(w, "%s %s  %s  %s  %s  %s%s\n", marker, sPad, cPad, stPad, gPad, sp, wtSfx)
		}
	}
	return 0
}

func fitPath(pathText string, ttyCols, prefixCols, extraSfx int) string {
	if ttyCols <= 0 {
		return pathText
	}
	budget := max(8, ttyCols-prefixCols-extraSfx)
	if constants.VisibleWidth(pathText) <= budget {
		return pathText
	}
	trimmed := strings.TrimRight(pathText, "/")
	base := filepath.Base(trimmed)
	if base != "" && strings.Contains(strings.Trim(pathText, "/"), "/") {
		tail := "/" + base
		tailW := constants.VisibleWidth(tail)
		if tailW+2 <= budget {
			headBudget := budget - tailW - 1
			prefixLen := len(pathText) - len(tail)
			if prefixLen < 1 {
				prefixLen = 1
			}
			head := strings.TrimRight(constants.TruncVisible(pathText[:prefixLen], headBudget+1, "…"), "…")
			cand := head + "…" + tail
			if constants.VisibleWidth(cand) <= budget {
				return cand
			}
		}
	}
	return constants.TruncVisible(pathText, budget, "…")
}

func padCols(cols []string, n int) []string {
	for len(cols) < n {
		cols = append(cols, "")
	}
	return cols[:n]
}

func parseTS(raw string, fallback float64) float64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
		return v
	}
	return fallback
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func cmpInt64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

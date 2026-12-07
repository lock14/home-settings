// Package preview implements the live ANSI session preview renderer, fzf
// wrap-width model, switcher placeholder TTY streaming, and --follow loop.
package preview

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/theme"
)

const defaultPreviewInterval = 0.2

var entryPPID = os.Getppid()

// FleetColumns holds computed column labels and terminal widths for a fleet table.
type FleetColumns struct {
	StateLabels []string
	GitLabels   []string
	SessW       int
	CliW        int
	StateW      int
	GitW        int
}

// ComputeFleetColumns computes aligned column labels and widths across entries.
func ComputeFleetColumns(entries []fleet.Entry, minSessW, maxSessW, maxCliW, maxGitW int) FleetColumns {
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
		if w := constants.VisibleWidth(e.Sess); w > sessW {
			sessW = w
		}
		if w := constants.VisibleWidth(e.AICLI); w > cliW {
			cliW = w
		}
		if w := constants.VisibleWidth(stLbl); w > stateW {
			stateW = w
		}
		if w := constants.VisibleWidth(gitLbl); w > gitW {
			gitW = w
		}
	}
	if sessW > maxSessW {
		sessW = maxSessW
	}
	if sessW < minSessW {
		sessW = minSessW
	}
	if cliW > maxCliW {
		cliW = maxCliW
	}
	if cliW < 5 {
		cliW = 5
	}
	if stateW > 16 {
		stateW = 16
	}
	if stateW < 5 {
		stateW = 5
	}
	if gitW > maxGitW {
		gitW = maxGitW
	}
	if gitW < 6 {
		gitW = 6
	}
	return FleetColumns{
		StateLabels: stateLabels,
		GitLabels:   gitLabels,
		SessW:       sessW,
		CliW:        cliW,
		StateW:      stateW,
		GitW:        gitW,
	}
}

// FormatFleetSessionsLines formats "<session>\t<ansi_display>" rows across entries for fzf.
func FormatFleetSessionsLines(entries []fleet.Entry, esc map[string]string, paneW int) []string {
	if len(entries) == 0 {
		return nil
	}
	maxSessW, maxCliW, maxGitW := 24, 10, 24
	if paneW > 0 && paneW < 68 {
		maxSessW, maxCliW, maxGitW = 16, 8, 14
	} else if paneW >= 68 && paneW < 84 {
		maxSessW, maxCliW, maxGitW = 20, 9, 18
	}
	cols := ComputeFleetColumns(entries, 8, maxSessW, maxCliW, maxGitW)
	nf := constants.UseNerdFonts()
	curGlyph, attnGlyph := "*", "!"
	if nf {
		curGlyph, attnGlyph = "▸", "󰂚"
	}
	rows := make([]string, 0, len(entries))
	for i, e := range entries {
		stLbl := cols.StateLabels[i]
		gitLbl := cols.GitLabels[i]
		attnC := esc["ORANGE"]
		if e.State == "DONE" {
			attnC = esc["GREEN"]
		}
		sPad := constants.PadVisible(constants.TruncVisible(e.Sess, cols.SessW, "…"), cols.SessW)
		cPad := constants.PadVisible(constants.TruncVisible(e.AICLI, cols.CliW, "…"), cols.CliW)
		stPad := constants.PadVisible(constants.TruncVisible(stLbl, cols.StateW, "…"), cols.StateW)
		gPad := constants.PadVisible(constants.TruncVisible(gitLbl, cols.GitW, "…"), cols.GitW)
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
		} else if gitLbl != "-" {
			cGit = esc["GREEN"]
		}
		wtSfx := ""
		if len(e.WorktreePeers) > 0 {
			wtSfx = " " + esc["YELLOW"] + "!" + esc["RESET"]
		}
		quitSfx := ""
		if e.QuitErr != "" {
			quitSfx = " " + esc["ORANGE"] + "[unsaved]" + esc["RESET"]
		}
		display := fmt.Sprintf("%s %s%s%s  %s%s%s  %s%s%s  %s%s%s  %s%s%s%s%s",
			marker,
			cSess, sPad, esc["RESET"],
			esc["BASE0"], cPad, esc["RESET"],
			cState, stPad, esc["RESET"],
			cGit, gPad, esc["RESET"],
			esc["BASE01"], e.ShortPath, esc["RESET"],
			wtSfx, quitSfx,
		)
		rows = append(rows, e.Sess+"\t"+display)
	}
	return rows
}

type previewCache struct {
	workdir        string
	gitBranch      string
	gitDirty       bool
	gitDetail      string
	wtRoots        map[string]string
	peerWorkdirs   map[string]string
	lastVCSMono    time.Time
	lastQuitMono   time.Time
	lastRawQuitErr string
	lastState      string
}

func newPreviewCache() *previewCache {
	return &previewCache{
		gitBranch:    "-",
		gitDetail:    "-",
		wtRoots:      make(map[string]string),
		peerWorkdirs: make(map[string]string),
	}
}

// ExpandedCellWidths expands tabs and strips ANSI escapes, returning per-glyph display widths.
func ExpandedCellWidths(text string, tabstop int) []int {
	clean := constants.StripANSI(text)
	if clean == "" {
		return nil
	}
	ts := tabstop
	if ts <= 0 {
		ts = 8
	}
	var widths []int
	logicalCol := 0
	for _, r := range clean {
		switch {
		case r == '\t':
			step := ts - (logicalCol % ts)
			for i := 0; i < step; i++ {
				widths = append(widths, 1)
			}
			logicalCol += step
		case r < 0x20 || (r >= 0x7F && r < 0xA0):
			continue
		case r >= 0x20 && r < 0x7F:
			widths = append(widths, 1)
			logicalCol++
		case r == 0xFE0F:
			if len(widths) > 0 && widths[len(widths)-1] == 1 {
				widths[len(widths)-1] = 2
				logicalCol++
			}
		case (r >= 0xFE00 && r <= 0xFE0E) || (r >= 0xE0100 && r <= 0xE01EF) ||
			r == 0x200B || r == 0x200C || r == 0x200D || r == 0x2060 || r == 0xFEFF:
			continue
		case (r >= 0xE000 && r <= 0xF8FF) || (r >= 0xF0000 && r <= 0x10FFFF):
			widths = append(widths, 1)
			logicalCol++
		default:
			if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
				continue
			}
			cw := 1
			if r >= 0x1F300 || constants.IsWideEastAsian(r) {
				cw = 2
			}
			widths = append(widths, cw)
			logicalCol += cw
		}
	}
	return widths
}

// AnsiVisibleWidth returns terminal column width after stripping ANSI escapes and expanding tabs.
func AnsiVisibleWidth(text string, tabstop int) int {
	sum := 0
	for _, w := range ExpandedCellWidths(text, tabstop) {
		sum += w
	}
	return sum
}

// ResolveFzfWrapConfig resolves (wrapSignWidth, tabstop) from FZF_DEFAULT_OPTS_FILE and FZF_DEFAULT_OPTS.
func ResolveFzfWrapConfig() (int, int) {
	wrapSign := "↳ "
	var previewWrapSign *string
	tabstop := 8
	var rawChunks []string
	if optsFile := strings.TrimSpace(os.Getenv("FZF_DEFAULT_OPTS_FILE")); optsFile != "" {
		if raw, err := os.ReadFile(constants.ExpandUser(optsFile)); err == nil {
			rawChunks = append(rawChunks, string(raw))
		}
	}
	if optsEnv := strings.TrimSpace(os.Getenv("FZF_DEFAULT_OPTS")); optsEnv != "" {
		rawChunks = append(rawChunks, optsEnv)
	}
	for _, chunk := range rawChunks {
		tokens := constants.SplitShellWords(chunk)
		for i := 0; i < len(tokens); {
			tok := tokens[i]
			switch {
			case tok == "--wrap-sign" && i+1 < len(tokens):
				wrapSign = tokens[i+1]
				i += 2
			case strings.HasPrefix(tok, "--wrap-sign="):
				wrapSign = tok[len("--wrap-sign="):]
				i++
			case tok == "--preview-wrap-sign" && i+1 < len(tokens):
				v := tokens[i+1]
				previewWrapSign = &v
				i += 2
			case strings.HasPrefix(tok, "--preview-wrap-sign="):
				v := tok[len("--preview-wrap-sign="):]
				previewWrapSign = &v
				i++
			case tok == "--tabstop" && i+1 < len(tokens):
				if v, err := strconv.Atoi(tokens[i+1]); err == nil && v > 0 {
					tabstop = v
				}
				i += 2
			case strings.HasPrefix(tok, "--tabstop="):
				if v, err := strconv.Atoi(tok[len("--tabstop="):]); err == nil && v > 0 {
					tabstop = v
				}
				i++
			default:
				i++
			}
		}
	}
	effSign := wrapSign
	if previewWrapSign != nil {
		effSign = *previewWrapSign
	}
	return AnsiVisibleWidth(effSign, tabstop), tabstop
}

// WrappedPreviewRows returns the visual row count of text inside a wrapped fzf preview box of width cols.
// Pass wrapSignW < 0 or tabstop <= 0 to resolve from FZF environment config.
func WrappedPreviewRows(text string, cols, wrapSignW, tabstop int) int {
	if cols <= 0 {
		return 1
	}
	if wrapSignW < 0 || tabstop <= 0 {
		cfgSignW, cfgTS := ResolveFzfWrapConfig()
		if wrapSignW < 0 {
			wrapSignW = cfgSignW
		}
		if tabstop <= 0 {
			tabstop = cfgTS
		}
	}
	widths := ExpandedCellWidths(text, tabstop)
	if len(widths) == 0 {
		return 1
	}
	effSignW := 0
	if wrapSignW >= 0 && wrapSignW < cols {
		effSignW = wrapSignW
	}
	rows := 1
	col := 0
	for _, cw := range widths {
		if col+cw > cols {
			if col > 0 {
				rows++
				col = effSignW
				if col+cw > cols && col > 0 {
					col = 0
				}
			}
			if cw > cols {
				col = cols
				continue
			}
		}
		col += cw
	}
	return rows
}

// CarrySGRPrefix returns the active SGR escape sequence remaining open at the end of lines ("" when reset).
func CarrySGRPrefix(lines []string) string {
	var fg, bg, ulC string
	// Preserve deterministic attribute emission order matching Python's insertion order.
	attrOrder := []string{"weight", "italic", "ul", "blink", "rev", "hide", "strike", "over"}
	attrs := make(map[string]string)

	for _, line := range lines {
		if !strings.Contains(line, "\x1b[") {
			continue
		}
		for _, m := range constants.FindSGRMatches(line) {
			body := m[2 : len(m)-1]
			if body == "" {
				fg, bg, ulC = "", "", ""
				clear(attrs)
				continue
			}
			parts := strings.Split(body, ";")
			for i := 0; i < len(parts); {
				tok := parts[i]
				switch {
				case tok == "" || tok == "0":
					fg, bg, ulC = "", "", ""
					clear(attrs)
					i++
				case (tok == "38" || tok == "48" || tok == "58") && i+1 < len(parts):
					mode := parts[i+1]
					span := 1
					if mode == "2" && i+4 < len(parts) {
						span = 5
					} else if mode == "5" && i+2 < len(parts) {
						span = 3
					}
					seq := strings.Join(parts[i:i+span], ";")
					switch tok {
					case "38":
						fg = seq
					case "48":
						bg = seq
					default:
						ulC = seq
					}
					i += span
				case strings.HasPrefix(tok, "38:"):
					fg = tok
					i++
				case strings.HasPrefix(tok, "48:"):
					bg = tok
					i++
				case strings.HasPrefix(tok, "58:"):
					ulC = tok
					i++
				case tok == "1" || tok == "2":
					attrs["weight"] = tok
					i++
				case tok == "22":
					delete(attrs, "weight")
					i++
				case tok == "3":
					attrs["italic"] = "3"
					i++
				case tok == "23":
					delete(attrs, "italic")
					i++
				case tok == "4" || strings.HasPrefix(tok, "4:"):
					if tok == "4:0" {
						delete(attrs, "ul")
					} else {
						attrs["ul"] = tok
					}
					i++
				case tok == "24":
					delete(attrs, "ul")
					i++
				case tok == "5" || tok == "6":
					attrs["blink"] = tok
					i++
				case tok == "25":
					delete(attrs, "blink")
					i++
				case tok == "7":
					attrs["rev"] = "7"
					i++
				case tok == "27":
					delete(attrs, "rev")
					i++
				case tok == "8":
					attrs["hide"] = "8"
					i++
				case tok == "28":
					delete(attrs, "hide")
					i++
				case tok == "9":
					attrs["strike"] = "9"
					i++
				case tok == "29":
					delete(attrs, "strike")
					i++
				case tok == "53":
					attrs["over"] = "53"
					i++
				case tok == "55":
					delete(attrs, "over")
					i++
				case tok == "39":
					fg = ""
					i++
				case tok == "49":
					bg = ""
					i++
				case tok == "59":
					ulC = ""
					i++
				default:
					if code, err := strconv.Atoi(tok); err == nil {
						if (code >= 30 && code <= 37) || (code >= 90 && code <= 97) {
							fg = tok
						} else if (code >= 40 && code <= 47) || (code >= 100 && code <= 107) {
							bg = tok
						}
					}
					i++
				}
			}
		}
	}
	var active []string
	for _, k := range attrOrder {
		if v := attrs[k]; v != "" {
			active = append(active, v)
		}
	}
	if fg != "" {
		active = append(active, fg)
	}
	if bg != "" {
		active = append(active, bg)
	}
	if ulC != "" {
		active = append(active, ulC)
	}
	if len(active) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(active, ";") + "m"
}

// SelectPreviewTail selects the bottommost non-blank viewport lines fitting inside previewLines.
// Pass wrapSignWOverride < 0 to use ResolveFzfWrapConfig().
func SelectPreviewTail(rawLines, headerLines []string, previewLines, previewCols, wrapSignWOverride int) []string {
	capLines := append([]string(nil), rawLines...)
	for len(capLines) > 0 && strings.TrimSpace(constants.StripANSI(capLines[len(capLines)-1])) == "" {
		capLines = capLines[:len(capLines)-1]
	}
	if len(capLines) == 0 {
		return nil
	}
	var tail []string
	var startIdx int
	if previewLines <= 0 {
		if len(capLines) > 35 {
			startIdx = len(capLines) - 35
			tail = append([]string(nil), capLines[startIdx:]...)
		} else {
			startIdx = 0
			tail = append([]string(nil), capLines...)
		}
	} else {
		signW, ts := ResolveFzfWrapConfig()
		if wrapSignWOverride >= 0 {
			signW = wrapSignWOverride
		}
		hdrRows := 0
		for _, hl := range headerLines {
			hdrRows += WrappedPreviewRows(hl, previewCols, signW, ts)
		}
		availRows := previewLines - hdrRows
		if availRows < 1 {
			availRows = 1
		}
		var pickedRev []string
		usedRows := 0
		for i := len(capLines) - 1; i >= 0; i-- {
			lnRows := WrappedPreviewRows(capLines[i], previewCols, signW, ts)
			if len(pickedRev) > 0 && usedRows+lnRows > availRows {
				break
			}
			pickedRev = append(pickedRev, capLines[i])
			usedRows += lnRows
			if usedRows >= availRows {
				break
			}
		}
		for i, j := 0, len(pickedRev)-1; i < j; i, j = i+1, j-1 {
			pickedRev[i], pickedRev[j] = pickedRev[j], pickedRev[i]
		}
		tail = pickedRev
		startIdx = len(capLines) - len(tail)
	}
	if startIdx > 0 && len(tail) > 0 &&
		!strings.HasPrefix(tail[0], "\x1b[0m") && !strings.HasPrefix(tail[0], "\x1b[m") {
		if sgrCarry := CarrySGRPrefix(capLines[:startIdx]); sgrCarry != "" {
			tail[0] = sgrCarry + tail[0]
		}
	}
	return tail
}

// ResolvePreviewInterval resolves streaming refresh interval in seconds, clamped to [0.02, 5.0].
func ResolvePreviewInterval(override float64) float64 {
	rawVal := override
	if rawVal <= 0 {
		if envS := strings.TrimSpace(os.Getenv("IDE_PREVIEW_INTERVAL")); envS != "" {
			if v, err := strconv.ParseFloat(envS, 64); err == nil && v > 0 {
				rawVal = v
			}
		}
	}
	val := defaultPreviewInterval
	if rawVal > 0 {
		val = rawVal
	}
	if val < 0.02 {
		return 0.02
	}
	if val > 5.0 {
		return 5.0
	}
	return val
}

// FormatSessionPreviewHeader renders ANSI workspace metadata lines for entry.
func FormatSessionPreviewHeader(
	entry fleet.Entry,
	esc map[string]string,
	gitBranch string,
	gitDirty bool,
	gitDetail string,
	quitErr string,
	peers []string,
) []string {
	stateLabel := entry.StateLabel
	if stateLabel == "" {
		stateLabel = entry.State
	}
	cRst := esc["RESET"]
	cState := theme.StateColor(entry.State, esc)
	cGit := esc["BASE01"]
	if gitDirty {
		cGit = esc["YELLOW"]
	} else if gitBranch != "-" {
		cGit = esc["GREEN"]
	}
	wsHdr := entry.Sess
	if constants.UseNerdFonts() {
		wsHdr = " " + entry.Sess
	}
	outLines := []string{
		fmt.Sprintf("%s%s%s  %s(focused: %s)%s", esc["BLUE"], wsHdr, cRst, esc["BASE01"], entry.ActiveRole, cRst),
		fmt.Sprintf(
			"%sAgent    :%s %s%s%s  %sState:%s %s%s%s",
			esc["BASE01"], cRst, esc["CYAN"], entry.AICLI, cRst,
			esc["BASE01"], cRst, cState, stateLabel, cRst,
		),
	}
	if entry.AIMsg != "" {
		outLines = append(
			outLines,
			fmt.Sprintf("%sMessage  :%s %s%s%s", esc["BASE01"], cRst, esc["BASE1"], entry.AIMsg, cRst),
		)
	}
	outLines = append(outLines,
		fmt.Sprintf("%sWorkspace:%s %s%s%s", esc["BASE01"], cRst, esc["BASE0"], entry.ShortPath, cRst),
		fmt.Sprintf("%sVCS      :%s %s%s%s", esc["BASE01"], cRst, cGit, gitDetail, cRst),
	)
	if quitErr != "" {
		outLines = append(
			outLines,
			fmt.Sprintf("%sWarning  :%s %s%s%s", esc["BASE01"], cRst, esc["ORANGE"], quitErr, cRst),
		)
	}
	if len(peers) > 0 {
		outLines = append(
			outLines,
			fmt.Sprintf(
				"%sWarning  :%s %sShared worktree with %s%s",
				esc["BASE01"], cRst, esc["YELLOW"], strings.Join(peers, ", "), cRst,
			),
		)
	}
	return outLines
}

package launcher

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/vcs"
)

// RenderDirectoryPreview renders ANSI workspace directory, active-session, VCS, and contents preview for `ide dir`.
func RenderDirectoryPreview(tc *tmux.Client, rawDir, curSess string, w io.Writer) int {
	candRaw := strings.TrimSpace(rawDir)
	if candRaw == "" {
		return 0
	}
	candAbs, err := filepath.Abs(constants.ExpandUser(candRaw))
	if err != nil {
		return 0
	}
	if st, err := os.Stat(candAbs); err != nil || !st.IsDir() {
		_, _ = fmt.Fprintf(w, "Directory '%s' does not exist.\n", candRaw)
		return 0
	}

	resolvedDir := hooks.ResolveWorkspaceTarget(candAbs)
	if resolvedDir == "" {
		resolvedDir = candAbs
	}
	sessName := hooks.SanitizeSessionName(resolvedDir)
	_, esc := theme.LoadActivePalette()
	tier := theme.DetectColorTier()
	useColor := tier != "nocolor"
	col := func(k string) string {
		if !useColor {
			return ""
		}
		return esc[k]
	}
	cRst, cB01, cB0 := col("RESET"), col("BASE01"), col("BASE0")
	cBlue, cCyan, cGreen, cYellow := col("BLUE"), col("CYAN"), col("GREEN"), col("YELLOW")
	nf := constants.UseNerdFonts()

	maxCols := parsePosIntEnv("FZF_PREVIEW_COLUMNS", "COLUMNS", 80)
	maxLines := parsePosIntEnv("FZF_PREVIEW_LINES", "LINES", 28)
	valBudget := maxCols - 12
	if valBudget < 12 {
		valBudget = 12
	}

	entries := fleet.Classify(tc, false, curSess)
	realResolved := evalPath(resolvedDir)
	realCand := evalPath(candAbs)
	var activeEntry *fleet.Entry
	for i := range entries {
		e := &entries[i]
		if e.Sess == sessName {
			activeEntry = e
			break
		}
		if e.Workdir != "" {
			rwd := evalPath(e.Workdir)
			if rwd == realResolved || rwd == realCand {
				activeEntry = e
				break
			}
		}
		if e.InitRoot != "" {
			rir := evalPath(e.InitRoot)
			if rir == realResolved || rir == realCand {
				activeEntry = e
				break
			}
		}
	}

	asciiUI := keymap.IsASCIIUI()
	ell, midTok, ruleCh := "…", "·", "─"
	if asciiUI {
		ell, midTok, ruleCh = ".", "|", "-"
	}
	hdrIco := ""
	if nf {
		hdrIco = " "
	}
	hdrCap := maxCols - 22
	if hdrCap < 8 {
		hdrCap = 8
	}
	hdrName := constants.TruncVisible(hdrIco+sessName, hdrCap, ell)
	var statusSfx string
	if activeEntry != nil {
		stLbl := activeEntry.StateLabel
		if stLbl == "" {
			stLbl = activeEntry.State
		}
		cSt := ""
		if useColor {
			cSt = theme.StateColor(activeEntry.State, esc)
		}
		statusSfx = fmt.Sprintf("%s(active:%s %s%s%s %s%s%s %s%s%s)%s",
			cB01, cRst, cCyan, activeEntry.AICLI, cRst, cB01, midTok, cRst, cSt, stLbl, cB01, cRst)
	} else {
		statusSfx = fmt.Sprintf("%s(not running)%s", cB01, cRst)
	}

	vcsRes := vcs.Summary(resolvedDir)
	cGit := cB01
	if vcsRes.Dirty {
		cGit = cYellow
	} else if vcsRes.BranchBadge != "-" {
		cGit = cGreen
	}

	pathVal := constants.TruncVisible(constants.ShortenHome(candAbs), valBudget, ell)
	out := []string{
		fmt.Sprintf("%s%s%s  %s", cBlue, hdrName, cRst, statusSfx),
		fmt.Sprintf("%sPath     :%s %s%s%s", cB01, cRst, cB0, pathVal, cRst),
	}
	absResolved, _ := filepath.Abs(resolvedDir)
	if absResolved != candAbs {
		targetVal := constants.TruncVisible(constants.ShortenHome(resolvedDir), valBudget, ell)
		out = append(out, fmt.Sprintf("%sTarget   :%s %s%s%s", cB01, cRst, cB0, targetVal, cRst))
	}
	vcsVal := constants.TruncVisible(vcsRes.Detail, valBudget, ell)
	out = append(out, fmt.Sprintf("%sVCS      :%s %s%s%s", cB01, cRst, cGit, vcsVal, cRst))

	var dirsList, filesList []string
	if dents, err := os.ReadDir(resolvedDir); err == nil {
		scanned := 0
		for _, dent := range dents {
			if dent.Name() == ".git" {
				continue
			}
			scanned++
			if scanned > 240 {
				break
			}
			isDir := dent.IsDir()
			if dent.Type()&os.ModeSymlink != 0 {
				if st, serr := os.Stat(filepath.Join(resolvedDir, dent.Name())); serr == nil && st.IsDir() {
					isDir = true
				}
			}
			if isDir {
				dirsList = append(dirsList, dent.Name())
			} else {
				filesList = append(filesList, dent.Name())
			}
		}
	}
	sortNames := func(xs []string) {
		sort.Slice(xs, func(i, j int) bool {
			di := strings.HasPrefix(xs[i], ".")
			dj := strings.HasPrefix(xs[j], ".")
			if di != dj {
				return !di
			}
			return strings.ToLower(xs[i]) < strings.ToLower(xs[j])
		})
	}
	sortNames(dirsList)
	sortNames(filesList)

	remRows := maxLines - len(out) - 2
	if remRows >= 2 && (len(dirsList) > 0 || len(filesList) > 0) {
		ruleW := maxCols - 14
		if ruleW > 36 {
			ruleW = 36
		}
		if ruleW < 4 {
			ruleW = 4
		}
		out = append(out, fmt.Sprintf(
			"%s%s Contents %s%s",
			cB01, strings.Repeat(ruleCh, 2), strings.Repeat(ruleCh, ruleW), cRst,
		))
		type item struct {
			isDir bool
			name  string
		}
		combined := make([]item, 0, len(dirsList)+len(filesList))
		for _, d := range dirsList {
			combined = append(combined, item{true, d})
		}
		for _, f := range filesList {
			combined = append(combined, item{false, f})
		}
		limit := remRows
		if len(combined) > remRows {
			limit = remRows - 1
		}
		if limit > 16 {
			limit = 16
		}
		if limit < 0 {
			limit = 0
		}
		dirIco, fileIco := "", ""
		if nf {
			dirIco, fileIco = " ", " "
		}
		itemCap := maxCols - 1
		if itemCap < 6 {
			itemCap = 6
		}
		for _, it := range combined[:minInt(limit, len(combined))] {
			cleanNm := strings.ReplaceAll(strings.ReplaceAll(it.name, "\n", " "), "\r", " ")
			if it.isDir {
				itemTxt := constants.TruncVisible("  "+dirIco+cleanNm+"/", itemCap, ell)
				out = append(out, fmt.Sprintf("%s%s%s", cBlue, itemTxt, cRst))
			} else {
				itemTxt := constants.TruncVisible("  "+fileIco+cleanNm, itemCap, ell)
				out = append(out, fmt.Sprintf("%s%s%s", cB0, itemTxt, cRst))
			}
		}
		if len(combined) > limit {
			out = append(out, fmt.Sprintf("%s  %s +%d more%s", cB01, ell, len(combined)-limit, cRst))
		}
	}

	if maxLines < 1 {
		maxLines = 1
	}
	if len(out) > maxLines {
		out = out[:maxLines]
	}
	_, _ = fmt.Fprintln(w, strings.Join(out, "\n"))
	return 0
}

func parsePosIntEnv(primary, fallback string, def int) int {
	for _, k := range []string{primary, fallback} {
		if raw := strings.TrimSpace(os.Getenv(k)); raw != "" {
			if v, err := strconv.Atoi(raw); err == nil && v > 0 {
				return v
			}
		}
	}
	return def
}

func evalPath(p string) string {
	if rp, err := filepath.EvalSymlinks(p); err == nil {
		return rp
	}
	abs, _ := filepath.Abs(p)
	return abs
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

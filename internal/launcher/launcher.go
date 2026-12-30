// Package launcher implements the interactive mono-tui New Workspace card,
// AI Agent switcher modal dialog, and directory preview renderer.
package launcher

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/ansi"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tty"
)

// AgentCycleOrder defines the canonical Tab-cycle order for AI CLI selection.
var AgentCycleOrder = []string{"agy", "claude", "codex"}

func reraiseFatalSignal(s os.Signal) {
	if sig, ok := s.(syscall.Signal); ok {
		signal.Reset(sig)
		_ = syscall.Kill(os.Getpid(), sig)
		time.Sleep(time.Second)
		os.Exit(128 + int(sig))
	}
	os.Exit(128)
}

var (
	csiURe     = regexp.MustCompile(`^(\d+)(?::\d+)*(?:;(\d+)(?::\d+)*)?u$`)
	modOtherRe = regexp.MustCompile(`^27;(\d+);(\d+)~$`)
)

func buildAgentChoices(initialAgent string) []string {
	cur := strings.TrimSpace(initialAgent)
	if cur == "" {
		cur = "agy"
	}
	choices := append([]string(nil), AgentCycleOrder...)
	found := false
	for _, c := range choices {
		if c == cur {
			found = true
			break
		}
	}
	if !found {
		choices = append([]string{cur}, choices...)
	}
	return choices
}

// FitANSICardCell fits content (preserving SGR escapes) to exact maxW terminal cells without border overflow.
func FitANSICardCell(content string, maxW int, cRst, ellipsis string) string {
	if maxW <= 0 {
		return ""
	}
	if ellipsis == "" {
		ellipsis = "…"
	}
	if ansi.VisibleWidth(content) <= maxW {
		return ansi.PadVisible(content, maxW)
	}
	return ansi.PadVisible(ansi.TruncVisible(content, maxW, ellipsis)+cRst, maxW)
}

type cardChrome struct {
	innerW     int
	leftMargin string
	topLine    string
	botLine    string
	sep        string
	vbar       string
}

func buildCardChrome(
	maxBoxW int, titlePlain string, minTitleW int, footerHints []string, cB01, cBlue, cRst string,
) cardChrome {
	cols, _ := tty.TerminalSize()
	if cols <= 0 {
		cols = 80
	}
	if cols < 36 {
		cols = 36
	}
	boxW := cols - 2
	if boxW < 34 {
		boxW = 34
	}
	if boxW > maxBoxW {
		boxW = maxBoxW
	}
	innerW := boxW - 2
	leftMargin := ""
	if cols >= boxW+2 {
		leftMargin = " "
	}
	asciiUI := keymap.IsASCIIUI()
	sep := " · "
	tl, tr, bl, br, hbar, vbar := "╭", "╮", "╰", "╯", "─", "│"
	if asciiUI {
		sep = " | "
		tl, tr, bl, br, hbar, vbar = "+", "+", "+", "+", "-", "|"
	}

	var topLine string
	if strings.TrimSpace(os.Getenv("IDE_SWITCHER_SESSION")) != "" {
		topLine = fmt.Sprintf("%s%s%s%s%s%s", leftMargin, cB01, tl, strings.Repeat(hbar, innerW), tr, cRst)
	} else {
		ell := "…"
		if asciiUI {
			ell = "."
		}
		titleCap := innerW - 2
		if titleCap < minTitleW {
			titleCap = minTitleW
		}
		if titleCap > innerW-1 {
			titleCap = innerW - 1
		}
		if titleCap < 1 {
			titleCap = 1
		}
		titleTrunc := ansi.TruncVisible(titlePlain, titleCap, ell)
		topFill := innerW - 1 - ansi.VisibleWidth(titleTrunc)
		if topFill < 0 {
			topFill = 0
		}
		topLine = fmt.Sprintf(
			"%s%s%s%s%s%s%s%s%s%s",
			leftMargin, cB01, tl, hbar, cBlue, titleTrunc, cB01, strings.Repeat(hbar, topFill), tr, cRst,
		)
	}

	ftrTxt := keymap.FormatCardFooter(footerHints, innerW, sep)
	botFill := innerW - 1 - ansi.VisibleWidth(ftrTxt)
	if botFill < 0 {
		botFill = 0
	}
	botLine := fmt.Sprintf(
		"%s%s%s%s%s%s%s%s",
		leftMargin, cB01, bl, hbar, ftrTxt, strings.Repeat(hbar, botFill), br, cRst,
	)
	return cardChrome{
		innerW: innerW, leftMargin: leftMargin, topLine: topLine, botLine: botLine, sep: sep, vbar: vbar,
	}
}

// PreviewCreateTarget computes the live target preview line and whether the directory already exists.
func PreviewCreateTarget(rawName string, useHook bool, parentDir string) (string, bool) {
	return PreviewCreateTargetWithJJ(rawName, useHook, parentDir, "")
}

// PreviewCreateTargetWithJJ computes the target preview line accounting for jj workspace creation.
func PreviewCreateTargetWithJJ(rawName string, useHook bool, parentDir, jjRoot string) (string, bool) {
	clean := strings.TrimSpace(rawName)
	if clean != "" {
		for _, seg := range strings.Split(strings.ReplaceAll(clean, "\\", "/"), "/") {
			if seg == ".." {
				return "(invalid '..' path segment)", false
			}
		}
	}
	if useHook {
		shown := clean
		if shown == "" {
			shown = "<name>"
		}
		return "ide_create_workspace " + shown, false
	}
	effParent := parentDir
	sfxNew := "(mkdir)"
	if jjRoot != "" {
		if strings.TrimSpace(os.Getenv("IDE_WORKSPACE_PARENT")) == "" {
			effParent = filepath.Dir(jjRoot)
		}
		sfxNew = "(jj workspace)"
	}
	if clean == "" {
		return envpath.ShortenHome(effParent) + "/<name> " + sfxNew, false
	}
	var cand string
	if strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "~/") || strings.HasPrefix(clean, "./") {
		cand, _ = filepath.Abs(envpath.ExpandUser(clean))
	} else {
		cand, _ = filepath.Abs(filepath.Join(effParent, clean))
	}
	if jjRoot != "" {
		if rel, rerr := filepath.Rel(jjRoot, cand); rerr == nil &&
			(rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))) {
			return "(cannot nest inside jj workspace)", false
		}
	}
	st, err := os.Stat(cand)
	exists := err == nil && st.IsDir()
	sfx := sfxNew
	if exists {
		sfx = "(exists)"
	}
	return envpath.ShortenHome(cand) + " " + sfx, exists
}

// CreateWorkspaceResult represents the outcome of RunCreateWorkspaceDialog.
type CreateWorkspaceResult struct {
	Mode   string // "launch" or "flip-open"
	Dir    string
	Agent  string
	Layout string
}

// RunCreateWorkspaceDialog renders the interactive "New IDE >" workspace creation card and provisions on Enter.
func RunCreateWorkspaceDialog(
	initialAgent, layoutMode, backLabel string, allowFlipOpen bool, initialName string,
) *CreateWorkspaceResult {
	agents := buildAgentChoices(initialAgent)
	curAgent := strings.TrimSpace(initialAgent)
	if curAgent == "" {
		curAgent = "agy"
	}
	agentIdx := 0
	for i, a := range agents {
		if a == curAgent {
			agentIdx = i
			break
		}
	}
	curLayout := "3pane"
	if layoutMode == "2pane" {
		curLayout = "2pane"
	}
	chars := []rune(initialName)
	cursor := len(chars)
	errMsg := ""

	srcDir := shellutil.FirstNonEmpty(strings.TrimSpace(os.Getenv("IDE_NEW_SOURCE_DIR")), envpath.SafeGetwd())
	if !tty.IsCharTTY(os.Stdin) || !tty.IsCharTTY(os.Stdout) {
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			return nil
		}
		typed := strings.TrimSpace(scanner.Text())
		if typed == "" {
			return nil
		}
		createdDir, createErr := hooks.CreateWorkspaceDirectoryFrom(typed, srcDir, 0, false)
		if createErr != "" || createdDir == "" {
			if createErr != "" {
				_, _ = fmt.Fprintf(os.Stderr, "Error: %s\n", createErr)
			}
			return nil
		}
		return &CreateWorkspaceResult{Mode: "launch", Dir: createdDir, Agent: agents[agentIdx], Layout: curLayout}
	}

	fd := int(os.Stdin.Fd())
	savedAttrs, err := tty.MakeRaw(fd)
	if err != nil {
		return nil
	}
	sigCh := make(chan os.Signal, 2)
	stopSig := make(chan struct{})
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	restoreTTY := func() {
		_ = tty.Restore(fd, savedAttrs)
		_, _ = io.WriteString(os.Stdout, "\x1b[H\x1b[2J\x1b[?25h")
	}
	go func() {
		select {
		case s := <-sigCh:
			restoreTTY()
			signal.Stop(sigCh)
			reraiseFatalSignal(s)
		case <-stopSig:
		}
	}()
	defer func() {
		signal.Stop(sigCh)
		close(stopSig)
		restoreTTY()
	}()

	nf := ansi.UseNerdFonts()
	tier := theme.DetectColorTier()
	_, esc := theme.LoadActivePalette()
	useColor := tier != "nocolor"
	col := func(k string) string {
		if !useColor {
			return ""
		}
		return esc[k]
	}
	cRst, cB01, cB0, cB1 := col("RESET"), col("BASE01"), col("BASE0"), col("BASE1")
	cBlue, cCyan, cGreen, cYellow, cOrange := col("BLUE"), col("CYAN"), col("GREEN"), col("YELLOW"), col("ORANGE")
	ptr := "▸"
	if keymap.IsASCIIUI() {
		ptr = ">"
	}
	hdrIco := ""
	if nf {
		hdrIco = " "
	}
	useHook := hooks.HasCreateWorkspaceHook()
	parentDir := hooks.DefaultWorkspaceParent()
	jjRoot := hooks.ResolveJJCreateRoot(srcDir)

	renderCard := func() {
		footerHints := keymap.CreateWorkspaceFooterHints(allowFlipOpen, backLabel)
		ch := buildCardChrome(78, " "+hdrIco+"New IDE Workspace ", 6, footerHints, cB01, cBlue, cRst)
		ell := "…"
		if ch.sep == " | " {
			ell = "."
		}
		boxRow := func(content string) string {
			fitted := FitANSICardCell(content, ch.innerW-2, cRst, ell)
			return fmt.Sprintf("%s%s%s%s %s %s%s%s", ch.leftMargin, cB01, ch.vbar, cRst, fitted, cB01, ch.vbar, cRst)
		}

		nameStr := string(chars)
		promptPfx := keymap.NewWorkspacePrompt
		availInputW := ch.innerW - 2 - len(promptPfx) - 1
		if availInputW < 8 {
			availInputW = 8
		}
		startIdx := 0
		for cursor > startIdx && ansi.VisibleWidth(string(chars[startIdx:cursor])) > availInputW {
			startIdx++
		}
		var visSlice []rune
		usedW := 0
		for _, r := range chars[startIdx:] {
			cw := ansi.CharCellWidth(r)
			if usedW+cw > availInputW {
				break
			}
			visSlice = append(visSlice, r)
			usedW += cw
		}
		shownName := string(visSlice)
		curOffsetCols := ansi.VisibleWidth(string(chars[startIdx:cursor]))
		nameRowContent := fmt.Sprintf("%s%s%s%s%s", cYellow, promptPfx, cB1, shownName, cRst)

		agentParts := make([]string, 0, len(agents))
		for idx, agName := range agents {
			if idx == agentIdx {
				agentParts = append(agentParts, fmt.Sprintf("%s%s %s%s%s", cCyan, ptr, cB1, agName, cRst))
			} else {
				agentParts = append(agentParts, fmt.Sprintf("%s  %s%s", cB01, agName, cRst))
			}
		}
		agentLbl := fmt.Sprintf("%sAgent  :%s %s", cB01, cRst, strings.Join(agentParts, "  "))
		if ansi.VisibleWidth(agentLbl) > ch.innerW-2 {
			agentLbl = fmt.Sprintf("%sAgent  :%s %s%s %s%s%s", cB01, cRst, cCyan, ptr, cB1, agents[agentIdx], cRst)
		}

		valMax := ch.innerW - 11
		if valMax < 8 {
			valMax = 8
		}
		layDesc := "3-pane inverted-T"
		if curLayout == "2pane" {
			layDesc = "2-pane side-by-side"
		}
		layLbl := fmt.Sprintf(
			"%sLayout :%s %s%s%s",
			cB01, cRst, cB0, ansi.TruncVisible(layDesc, valMax, ell), cRst,
		)

		tgtStr, tgtExists := PreviewCreateTargetWithJJ(nameStr, useHook, parentDir, jjRoot)
		tgtVal := ansi.TruncVisible(tgtStr, valMax, ell)
		tgtC := cGreen
		if tgtExists {
			tgtC = cYellow
		} else if useHook {
			tgtC = cCyan
		}
		tgtLbl := fmt.Sprintf("%sTarget :%s %s%s%s", cB01, cRst, tgtC, tgtVal, cRst)

		sessPreview := "-"
		sessColor := cB01
		if strings.TrimSpace(nameStr) != "" {
			base := filepath.Base(strings.TrimRight(nameStr, "/"))
			if base == "" || base == "." || base == "/" {
				base = nameStr
			}
			sessPreview = shellutil.SanitizeNameToken(base)
			sessColor = cBlue
		}
		sessLbl := fmt.Sprintf(
			"%sSession:%s %s%s%s",
			cB01, cRst, sessColor, ansi.TruncVisible(sessPreview, valMax, ell), cRst,
		)

		rowsOut := []string{
			ch.topLine,
			boxRow(""),
			boxRow(nameRowContent),
			boxRow(""),
			boxRow(agentLbl),
			boxRow(layLbl),
			boxRow(sessLbl),
			boxRow(tgtLbl),
		}
		if errMsg != "" {
			errCap := ch.innerW - 2
			if errCap < 10 {
				errCap = 10
			}
			cleanErr := ansi.TruncVisible(ansi.SanitizeAgentMsg(errMsg, 240), errCap, ell)
			rowsOut = append(rowsOut, boxRow(fmt.Sprintf("%s%s%s", cOrange, cleanErr, cRst)))
		} else {
			rowsOut = append(rowsOut, boxRow(""))
		}
		rowsOut = append(rowsOut, ch.botLine)

		inputRow1 := 3
		inputCol1 := len(ch.leftMargin) + 2 + len(promptPfx) + curOffsetCols + 1
		frame := fmt.Sprintf("\x1b[H\x1b[2J%s\x1b[%d;%dH\x1b[?25h", strings.Join(rowsOut, "\r\n"), inputRow1, inputCol1)
		_, _ = io.WriteString(os.Stdout, frame)
	}

	for {
		renderCard()
		kind, txt := ReadTTYKey(fd)
		if keymap.DialogCancelKinds[kind] {
			return nil
		}
		switch kind {
		case "ctrl-d":
			if len(chars) == 0 {
				return nil
			}
			if cursor < len(chars) {
				chars = append(chars[:cursor], chars[cursor+1:]...)
				errMsg = ""
			}
		case keymap.CreateWSFlipOpenKey:
			if allowFlipOpen {
				return &CreateWorkspaceResult{Mode: "flip-open", Agent: agents[agentIdx], Layout: curLayout}
			}
		case "tab":
			agentIdx = (agentIdx + 1) % len(agents)
		case "shift-tab":
			agentIdx = (agentIdx - 1 + len(agents)) % len(agents)
		case keymap.CreateWSLayoutKey:
			if curLayout == "3pane" {
				curLayout = "2pane"
			} else {
				curLayout = "3pane"
			}
		case "left":
			if cursor > 0 {
				cursor--
			}
		case "right":
			if cursor < len(chars) {
				cursor++
			}
		case "home":
			cursor = 0
		case "end":
			cursor = len(chars)
		case "word-left":
			for cursor > 0 && isWordSep(chars[cursor-1]) {
				cursor--
			}
			for cursor > 0 && !isWordSep(chars[cursor-1]) {
				cursor--
			}
		case "word-right":
			for cursor < len(chars) && isWordSep(chars[cursor]) {
				cursor++
			}
			for cursor < len(chars) && !isWordSep(chars[cursor]) {
				cursor++
			}
		case "backspace":
			if cursor > 0 {
				chars = append(chars[:cursor-1], chars[cursor:]...)
				cursor--
				errMsg = ""
			}
		case "delete":
			if cursor < len(chars) {
				chars = append(chars[:cursor], chars[cursor+1:]...)
				errMsg = ""
			}
		case "kill-bol":
			chars = append([]rune(nil), chars[cursor:]...)
			cursor = 0
			errMsg = ""
		case "kill-eol":
			chars = chars[:cursor]
			errMsg = ""
		case "kill-word":
			chars, cursor = DeletePrevWord(chars, cursor)
			errMsg = ""
		case "text":
			if txt != "" {
				ins := []rune(txt)
				next := make([]rune, 0, len(chars)+len(ins))
				next = append(next, chars[:cursor]...)
				next = append(next, ins...)
				next = append(next, chars[cursor:]...)
				chars = next
				cursor += len(ins)
				errMsg = ""
			}
		case "enter":
			candidate := strings.TrimSpace(string(chars))
			if candidate == "" {
				errMsg = "Enter a workspace name (or press Esc to cancel)."
				continue
			}
			_ = tty.Restore(fd, savedAttrs)
			_, _ = fmt.Fprintf(os.Stdout, "\x1b[H\x1b[2J%sCreating workspace '%s'...%s\n", cCyan, candidate, cRst)
			createdDir, createErr := hooks.CreateWorkspaceDirectoryFrom(candidate, srcDir, 0, true)
			if createdDir != "" && createErr == "" {
				return &CreateWorkspaceResult{
					Mode:   "launch",
					Dir:    createdDir,
					Agent:  agents[agentIdx],
					Layout: curLayout,
				}
			}
			errMsg = createErr
			if errMsg == "" {
				errMsg = fmt.Sprintf("Could not create workspace '%s'.", candidate)
			}
			if _, rerr := tty.MakeRaw(fd); rerr != nil {
				return nil
			}
		}
	}
}

// RunAgentPickerDialog renders the interactive AI Agent restart/switch modal for sess.
func RunAgentPickerDialog(sess, curAgent, curState, backLabel string) string {
	curClean := strings.TrimSpace(curAgent)
	if curClean == "" {
		curClean = "agy"
	}
	type agentOpt struct{ key, label string }
	options := []agentOpt{{key: "restart", label: "Restart " + curClean}}
	for _, cand := range AgentCycleOrder {
		if cand != curClean {
			options = append(options, agentOpt{key: cand, label: "Switch to " + cand})
		}
	}

	if !tty.IsCharTTY(os.Stdin) || !tty.IsCharTTY(os.Stdout) {
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			return ""
		}
		raw := strings.TrimSpace(scanner.Text())
		if raw == "restart" {
			return raw
		}
		for _, c := range AgentCycleOrder {
			if raw == c {
				return raw
			}
		}
		return ""
	}

	fd := int(os.Stdin.Fd())
	savedAttrs, err := tty.MakeRaw(fd)
	if err != nil {
		return ""
	}
	sigCh := make(chan os.Signal, 2)
	stopSig := make(chan struct{})
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	restoreTTY := func() {
		_ = tty.Restore(fd, savedAttrs)
		_, _ = io.WriteString(os.Stdout, "\x1b[H\x1b[2J\x1b[?25h")
	}
	go func() {
		select {
		case s := <-sigCh:
			restoreTTY()
			signal.Stop(sigCh)
			reraiseFatalSignal(s)
		case <-stopSig:
		}
	}()
	defer func() {
		signal.Stop(sigCh)
		close(stopSig)
		restoreTTY()
	}()

	selIdx := 0
	if curState == "QUOTA" && len(options) > 1 {
		selIdx = 1
	}
	nf := ansi.UseNerdFonts()
	tier := theme.DetectColorTier()
	_, esc := theme.LoadActivePalette()
	useColor := tier != "nocolor"
	col := func(k string) string {
		if !useColor {
			return ""
		}
		return esc[k]
	}
	cRst, cB01, cB0 := col("RESET"), col("BASE01"), col("BASE0")
	cB1, cBlue, cCyan := col("BASE1"), col("BLUE"), col("CYAN")
	stKey := curState
	if stKey == "" {
		stKey = "IDLE"
	}
	cState := ""
	if useColor {
		cState = theme.StateColor(stKey, esc)
	}
	ptr := "▸"
	if keymap.IsASCIIUI() {
		ptr = ">"
	}
	aiIco := ""
	if nf {
		aiIco = "󰚩 "
	}

	renderAgentCard := func() {
		titleSep := keymap.UIHintSep()
		ch := buildCardChrome(64, fmt.Sprintf(" %sAI Agent%s%s ", aiIco, titleSep, sess), 8,
			keymap.AgentPickerFooterHints(backLabel, len(options)), cB01, cBlue, cRst)
		ell := "…"
		if ch.sep == " | " {
			ell = "."
		}
		row := func(txtLine string) string {
			fitted := FitANSICardCell(txtLine, ch.innerW-2, cRst, ell)
			return fmt.Sprintf("%s%s%s%s %s %s%s%s", ch.leftMargin, cB01, ch.vbar, cRst, fitted, cB01, ch.vbar, cRst)
		}
		curRow := fmt.Sprintf(
			"%sCurrent:%s %s%s%s  %sState:%s %s%s%s",
			cB01, cRst, cCyan, curClean, cRst, cB01, cRst, cState, stKey, cRst,
		)
		rowsOut := []string{
			ch.topLine,
			row(curRow),
			row(""),
		}
		lblCap := ch.innerW - 9
		if lblCap < 8 {
			lblCap = 8
		}
		for idx, opt := range options {
			numHint := fmt.Sprintf("%d.", idx+1)
			cleanLbl := ansi.TruncVisible(opt.label, lblCap, ell)
			if idx == selIdx {
				rowsOut = append(rowsOut, row(fmt.Sprintf("%s%s %s %s%s%s", cCyan, ptr, numHint, cB1, cleanLbl, cRst)))
			} else {
				rowsOut = append(rowsOut, row(fmt.Sprintf("  %s%s%s %s%s%s", cB01, numHint, cRst, cB0, cleanLbl, cRst)))
			}
		}
		rowsOut = append(rowsOut, row(""), ch.botLine)
		_, _ = io.WriteString(os.Stdout, "\x1b[?25l\x1b[H\x1b[2J"+strings.Join(rowsOut, "\r\n"))
	}

	for {
		renderAgentCard()
		kind, txt := ReadTTYKey(fd)
		if keymap.DialogCancelKinds[kind] || kind == "ctrl-d" {
			return ""
		}
		if kind == "text" {
			if keymap.AgentPickerCancelText[txt] {
				return ""
			}
			switch txt {
			case "j":
				selIdx = (selIdx + 1) % len(options)
				continue
			case "k":
				selIdx = (selIdx - 1 + len(options)) % len(options)
				continue
			}
			if nVal, err := strconv.Atoi(txt); err == nil && nVal >= 1 && nVal <= len(options) {
				return options[nVal-1].key
			}
		}
		switch kind {
		case "down", "tab":
			selIdx = (selIdx + 1) % len(options)
		case "up", "shift-tab":
			selIdx = (selIdx - 1 + len(options)) % len(options)
		case "enter":
			return options[selIdx].key
		}
	}
}

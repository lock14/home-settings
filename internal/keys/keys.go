// Package keys renders the responsive Solarized Dark IDE keybinding cheatsheet
// (80x24 compact and >=104x30 wide tiers) without shell minification.
package keys

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/theme"
)

type row struct {
	lKey, lDesc string
	rKey, rDesc string
}

type section struct {
	lTitle, rTitle string
	rows           []row
}

var compactSections = []section{
	{
		lTitle: "PANES & LAYOUT", rTitle: "SESSIONS & SWITCHER",
		rows: []row{
			{"Alt+a / e / t", "Focus AI/Ed/Shell", "Alt+w / Prefix+w", "Switch (Tab=multi)"},
			{"Alt+h / j / k / l", "Move pane focus", "Alt+n / Alt+o", "New WS / open dir"},
			{"Alt+Shift+H/J/K/L", "Swap active pane", "Ctrl+y/o / Alt+r", "Ack, PR, or agent"},
			{"Alt+Shift+Arrows", "Resize (+ drag)", "Alt+Shift+W", "Jump to waiting AI"},
			{"Alt+Shift+A/E/T", "Park AI/Ed/Shell", "Alt+Shift+M", "Open sys monitor"},
			{"Alt+u / Prefix+v", "Enter copy-mode", "Click top bar", "Focus, Help, menu"},
			{"Alt+z, Prefix+|/-", "Zoom / split pane", "v <f> / icd [dir]", "Edit / workspace cd"},
			{"Prefix+b / r", "Top bar / refresh", ":Q / Alt+q", "Quit (+Shift force)"},
		},
	},
	{
		lTitle: "EDITOR (Space = Leader)", rTitle: "CLIPBOARD, LINKS & HELP",
		rows: []row{
			{"Space ff / fg", "Find file / grep", "Mouse drag / 2x", "Select & copy text"},
			{"Space gs / a / t", "Git / AI / Shell", "Alt+c / Alt+v", "Copy+clear / paste"},
			{"Space m", "Markdown preview", "Ctrl/Alt+Click", "Open link / LSP def"},
			{"H / L  (Normal)", "Prev/next buffer", "Mouse4/5 / Ctrl+o", "Jump back/forward"},
			{"Ctrl+h/j/k/l", "Editor split nav", "Alt+? / Prefix+?", "Key guide (or F1)"},
		},
	},
	{
		lTitle: "FILE TREE (mini.files)", rTitle: "SEND TO AI PROMPT",
		rows: []row{
			{"Space e / Space E", "Open mini.files", "Space a / A (Vis)", "Send/stage lines"},
			{"h/l or Left/Right", "Parent / open", "Space il / if", "Send line / file"},
			{"Enter  (in tree)", "Open file / dir", "Space ia / id", "Stage file / diags"},
			{"=      (in tree)", "Apply file edits", ":IdeSend[!] [ws]", "Stage to other WS"},
			{"g? / q (in tree)", "Help / close tree", "a   (copy-mode)", "Send copy selection"},
		},
	},
}

var wideSections = []section{
	{
		lTitle: "PANES & LAYOUT", rTitle: "SESSIONS & SWITCHER",
		rows: []row{
			{"Alt+a / e / t", "Focus AI, Editor, or Shell", "Alt+w / Prefix+w", "Open session switcher"},
			{"Alt+h / j / k / l", "Move focus between panes", "Alt+n / Alt+o", "New workspace or open dir"},
			{"Alt+Shift+H/J/K/L", "Swap active pane", "Alt+Shift+W", "Jump to waiting AI session"},
			{"Alt+Shift+Arr/Drag", "Resize pane or drag border", "Alt+l / h (Alt+w)", "Dock or undock live AI"},
			{"Alt+Shift+A/E/T", "Hide or show AI/Ed/Shell", "Ctrl+y / o (Alt+w)", "Ack attention or open PR"},
			{"Alt+u / Prefix+v", "Enter scrollback copy-mode", "Alt+r     (Alt+w)", "Switch or restart AI agent"},
			{"Alt+z", "Zoom active pane full-screen", "Tab/Ctrl+x (Alt+w)", "Multi-select or close WS"},
			{"Prefix+| / -", "Split pane right or below", "Alt+Shift+M", "System monitor (Prefix+m)"},
			{"Prefix+b", "Toggle top status bar", "v <file> / icd", "Edit file or workspace cd"},
			{"Prefix+r", "Refresh sessions and themes", "Alt+q / Alt+Shift+Q", "Quit or force-quit (:Q)"},
		},
	},
	{
		lTitle: "EDITOR (Space = Leader)", rTitle: "CLIPBOARD, LINKS & HELP",
		rows: []row{
			{"Space ff / fb", "Find files or open buffers", "Mouse drag / 2x", "Select and copy text"},
			{"Space fg", "Live grep across workspace", "Alt+c / Alt+v", "Copy selection or paste"},
			{"Space gs / a / t", "Git status, AI, or Shell", "Ctrl / Alt+Click", "Open link or LSP definition"},
			{"Space m", "Toggle Markdown preview", "Mouse4/5 / Ctrl+o/i", "Jump back or forward"},
			{"H / L  (Normal)", "Previous or next buffer", "Click top bar", "Switch role, WS, or menu"},
			{"Ctrl+h / j / k / l", "Navigate Editor splits", "Alt+? / Prefix+?", "Keybinding guide (or F1)"},
		},
	},
	{
		lTitle: "FILE TREE (mini.files)", rTitle: "SEND TO AI PROMPT",
		rows: []row{
			{"Space e", "Open tree at current file", "Space a / A (Vis)", "Send or stage lines to AI"},
			{"Space E", "Open tree at workspace root", "Space il / if", "Send line or file ref"},
			{"h/l or Left/Right", "Parent dir or open entry", "Space ia / id", "Stage file or diagnostics"},
			{"Enter  (in tree)", "Confirm and open entry", ":IdeSend [session]", "Stage buffer or range to WS"},
			{"=      (in tree)", "Apply pending file edits", ":IdeSend! [sess]", "Stage and switch to target"},
			{"g? / q (in tree)", "Tree help or close explorer", "a   (copy-mode)", "Send tmux selection to AI"},
		},
	},
}

// Render writes the formatted IDE keybinding cheatsheet to w.
func Render(w io.Writer, cols, rows int) {
	_, esc := theme.LoadActivePalette()
	cOrange, cBlue, cCyan := esc["ORANGE"], esc["BLUE"], esc["CYAN"]
	cBase0, cBase01, cReset := esc["BASE0"], esc["BASE01"], esc["RESET"]

	titlePfx := " "
	hdrPad := strings.Repeat(" ", 16)
	hdrPadWide := strings.Repeat(" ", 43)
	if !constants.UseNerdFonts() {
		titlePfx = ""
		hdrPad = strings.Repeat(" ", 18)
		hdrPadWide = strings.Repeat(" ", 45)
	}

	compact := resolveCompactMode(cols, rows)
	if compact {
		_, _ = fmt.Fprintf(
			w,
			" %s%sIDE Workspace & Editor Keybindings%s%s[q / Esc / F1 to close]%s\n",
			cOrange, titlePfx, cBase01, hdrPad, cReset,
		)
		for _, sec := range compactSections {
			lBar := strings.Repeat("─", max(1, 32-len(sec.lTitle)))
			rBar := strings.Repeat("─", max(1, 30-len(sec.rTitle)))
			_, _ = fmt.Fprintf(
				w,
				" %s── %s%s %s%s  ── %s%s %s%s%s\n",
				cBase01, cBlue, sec.lTitle, cBase01, lBar,
				cBlue, sec.rTitle, cBase01, rBar, cReset,
			)
			for _, r := range sec.rows {
				_, _ = fmt.Fprintf(
					w,
					" %s%-17s%s %-17s  %s%-17s%s %s%s\n",
					cCyan, r.lKey, cBase0, r.lDesc,
					cCyan, r.rKey, cBase0, r.rDesc, cReset,
				)
			}
		}
		return
	}

	_, _ = fmt.Fprintf(
		w,
		"\n  %s%sIDE Workspace & Editor Keybindings%s%s[q / Esc / F1 to close]%s\n",
		cOrange, titlePfx, cBase01, hdrPadWide, cReset,
	)
	for _, sec := range wideSections {
		lBar := strings.Repeat("─", max(1, 45-len(sec.lTitle)))
		rBar := strings.Repeat("─", max(1, 45-len(sec.rTitle)))
		_, _ = fmt.Fprintf(
			w,
			"\n  %s── %s%s %s%s    ── %s%s %s%s%s\n",
			cBase01, cBlue, sec.lTitle, cBase01, lBar,
			cBlue, sec.rTitle, cBase01, rBar, cReset,
		)
		for _, r := range sec.rows {
			_, _ = fmt.Fprintf(
				w,
				"  %s%-19s%s  %-28s    %s%-19s%s  %s%s\n",
				cCyan, r.lKey, cBase0, r.lDesc,
				cCyan, r.rKey, cBase0, r.rDesc, cReset,
			)
		}
	}
}

func resolveCompactMode(cols, rows int) bool {
	switch strings.ToUpper(strings.TrimSpace(os.Getenv("IDE_KEYS_STYLE"))) {
	case "COMPACT":
		return true
	case "SPACIOUS", "WIDE":
		return false
	}
	if cols <= 0 {
		cols, _ = strconv.Atoi(os.Getenv("COLUMNS"))
	}
	if rows <= 0 {
		rows, _ = strconv.Atoi(os.Getenv("LINES"))
	}
	return (cols > 0 && cols < 104) || (rows > 0 && rows < 30)
}

type winsize struct {
	Row uint16
	Col uint16
	X   uint16
	Y   uint16
}

// TerminalSize returns (cols, rows) for stdout if connected to a TTY.
func TerminalSize() (int, int) {
	var ws winsize
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		os.Stdout.Fd(),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&ws)),
	)
	if errno == 0 && ws.Col > 0 && ws.Row > 0 {
		return int(ws.Col), int(ws.Row)
	}
	return 0, 0
}

// Run displays the cheatsheet and waits for q/Esc/F1 when interactive.
func Run() int {
	cols, rows := TerminalSize()
	isTTY := isTerminal(os.Stdin) && isTerminal(os.Stdout)
	noWait := os.Getenv("IDE_KEYS_NO_WAIT") == "1"
	swSess := os.Getenv("IDE_SWITCHER_SESSION")
	swUnzoom := false

	if isTTY && !noWait && swSess != "" {
		out, err := exec.Command(
			"tmux", "display-message", "-p", "-t", "="+swSess+":",
			"#{window_zoomed_flag} #{window_height} #{window_width}",
		).Output()
		if err == nil {
			fields := strings.Fields(string(out))
			if len(fields) == 3 {
				if r, err := strconv.Atoi(fields[1]); err == nil {
					rows = r
				}
				if c, err := strconv.Atoi(fields[2]); err == nil {
					cols = c
				}
				if fields[0] == "0" {
					if exec.Command("tmux", "resize-pane", "-Z", "-t", "="+swSess+":").Run() == nil {
						swUnzoom = true
						if rows > 1 {
							rows--
						}
					}
				}
			}
		}
	}
	if swUnzoom {
		defer func() {
			_ = exec.Command("tmux", "resize-pane", "-Z", "-t", "="+swSess+":").Run()
		}()
	}

	Render(os.Stdout, cols, rows)
	if !isTTY || noWait {
		return 0
	}

	fd := int(os.Stdin.Fd())
	savedState, err := SetNonCanon(fd)
	if err == nil {
		defer func() { _ = Restore(fd, savedState) }()
	}
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	stopSig := make(chan struct{})
	defer func() {
		signal.Stop(sigCh)
		close(stopSig)
	}()
	go func() {
		select {
		case <-sigCh:
			if savedState != nil {
				_ = Restore(fd, savedState)
			}
			if swUnzoom {
				_ = exec.Command("tmux", "resize-pane", "-Z", "-t", "="+swSess+":").Run()
			}
			os.Exit(0)
		case <-stopSig:
		}
	}()

	var b [1]byte
	for {
		n, rerr := syscall.Read(fd, b[:])
		if rerr != nil || n == 0 {
			break
		}
		if b[0] == 0x1b {
			var rest []byte
			for len(rest) < 6 && WaitReadable(fd, 20*time.Millisecond) {
				var nxt [1]byte
				m, nerr := syscall.Read(fd, nxt[:])
				if nerr != nil || m == 0 {
					break
				}
				rest = append(rest, nxt[0])
			}
			switch string(rest) {
			case "", "?", "OP", "[11~", "[[A", "[27u", "[63;3u":
				return 0
			}
			continue
		}
		switch b[0] {
		case 'q', 'Q', '?', ' ', '\r', '\n', 0x03, 0x04:
			return 0
		}
	}
	return 0
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}

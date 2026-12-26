package switcher

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/tmux"
)

// OuterSwitcherSnapshot holds a single-round-trip tmux client, session, and pane topology snapshot for Alt+w.
type OuterSwitcherSnapshot struct {
	ServerUp        bool
	ServerPID       string
	SockPath        string
	TmuxConfLoaded  bool
	TmuxConfVer     string
	OriginSess      string
	CurSess         string
	ClientName      string
	RawCur          string
	ClientW         int
	ClientH         int
	ExistingSw      string
	AllSessions     map[string]bool
	RawIdeSessions  []fleet.RawSession
	PaneRows        []fleet.PaneRow
	PaneDockMap     map[string]dock.PaneInfo
	SessPanes       map[string][]dock.SessPaneBrief
	WinActivePane   map[string]string
	FocusedSessions map[string]bool
}

func tmuxDquote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`)
	return `"` + r.Replace(s) + `"`
}

// QueryOuterSwitcherSnapshot collects client, session, and pane topology for Alt+w in one tmux IPC round-trip.
func QueryOuterSwitcherSnapshot(tc *tmux.Client, targetArg string) *OuterSwitcherSnapshot {
	snap := &OuterSwitcherSnapshot{
		ClientW:         160,
		ClientH:         48,
		AllSessions:     make(map[string]bool),
		PaneDockMap:     make(map[string]dock.PaneInfo),
		SessPanes:       make(map[string][]dock.SessPaneBrief),
		WinActivePane:   make(map[string]string),
		FocusedSessions: make(map[string]bool),
	}
	sessFields := append(append([]string{"SESS"}, fleet.SessionFmtFields...),
		"#{session_id}", "#{pid}", "#{socket_path}", "#{@ide_tmux_conf_loaded}",
		"#{@ide_switcher}", "#{@ide_sw_client}", "#{@ide_sw_done}",
		"#{@ide_sw_docked_sess}", "#{@ide_sw_selected_sess}", "#{@ide_tmux_conf_ver}",
	)
	paneFields := append(append([]string{"PANE"}, fleet.PaneFmtFields...), "#{@ide_owner_sess}", "#{@ide_sw_docked_by}")
	out, rc := tc.Runner.Run(
		"list-clients", "-F", strings.Join([]string{
			"CL", "#{client_name}", "#{session_name}", "#{session_id}", "#{client_activity}",
			"#{client_width}", "#{client_height}", "#{client_flags}", "#{socket_path}",
		}, constants.TmuxSep),
		";",
		"list-sessions", "-F", strings.Join(sessFields, constants.TmuxSep),
		";",
		"list-panes", "-a", "-F", strings.Join(paneFields, constants.TmuxSep),
	)
	if rc != 0 || out == "" {
		return snap
	}
	snap.ServerUp = true
	clPfx := "CL" + constants.TmuxSep
	sessPfx := "SESS" + constants.TmuxSep
	panePfx := "PANE" + constants.TmuxSep

	type clientRow struct {
		name, sess, sid, sock string
		act, w, h             int
	}
	var clients []clientRow
	clientsByName := make(map[string]clientRow)
	focusedClients := make(map[string]bool)
	sessByID := make(map[string]string)
	swDockedMap := make(map[string]string)
	type swRow struct{ name, isSw, cl, done string }
	var swRows []swRow
	ideSessSet := make(map[string]bool)
	type paneCaller struct{ sess, owner string }
	paneCallerMap := make(map[string]paneCaller)

	nBase := len(fleet.SessionFmtFields)
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimRight(ln, "\r")
		switch {
		case strings.HasPrefix(ln, clPfx):
			cc := shellutil.SplitPadTrim(ln[len(clPfx):], constants.TmuxSep, 8)
			cname, csess, csid, cflags, csock := cc[0], cc[1], cc[2], cc[6], cc[7]
			cact, _ := strconv.Atoi(cc[3])
			cw, errW := strconv.Atoi(cc[4])
			if errW != nil || cw <= 0 {
				cw = 160
			}
			ch, errH := strconv.Atoi(cc[5])
			if errH != nil || ch <= 0 {
				ch = 48
			}
			if cname != "" {
				cr := clientRow{cname, csess, csid, csock, cact, cw, ch}
				clients = append(clients, cr)
				clientsByName[cname] = cr
			}
			if csock != "" && snap.SockPath == "" {
				snap.SockPath = csock
			}
			for _, tok := range strings.Split(cflags, ",") {
				if strings.TrimSpace(tok) == "focused" {
					if cname != "" {
						focusedClients[cname] = true
					}
					if csess != "" {
						snap.FocusedSessions[csess] = true
					}
					break
				}
			}
		case strings.HasPrefix(ln, sessPfx):
			sc := shellutil.SplitPad(ln[len(sessPfx):], constants.TmuxSep, nBase+10)
			sname := strings.TrimSpace(sc[0])
			if sname == "" {
				continue
			}
			snap.AllSessions[sname] = true
			if sid := strings.TrimSpace(sc[nBase]); sid != "" {
				sessByID[sid] = sname
			}
			if snap.ServerPID == "" && strings.TrimSpace(sc[nBase+1]) != "" {
				snap.ServerPID = strings.TrimSpace(sc[nBase+1])
			}
			if snap.SockPath == "" && strings.TrimSpace(sc[nBase+2]) != "" {
				snap.SockPath = strings.TrimSpace(sc[nBase+2])
			}
			if strings.TrimSpace(sc[nBase+3]) == "1" {
				snap.TmuxConfLoaded = true
			}
			if v := strings.TrimSpace(sc[nBase+9]); v != "" && snap.TmuxConfVer == "" {
				snap.TmuxConfVer = v
			}
			isSw := strings.TrimSpace(sc[nBase+4])
			swCl := strings.TrimSpace(sc[nBase+5])
			swDone := strings.TrimSpace(sc[nBase+6])
			swDocked := shellutil.FirstNonEmpty(strings.TrimSpace(sc[nBase+7]), strings.TrimSpace(sc[nBase+8]))
			if constants.IsSwitcherSessionName(sname) {
				swRows = append(swRows, swRow{sname, isSw, swCl, swDone})
				if swDocked != "" {
					swDockedMap[sname] = swDocked
				}
			}
			if parsed, ok := fleet.ParseRawSessionCols(sc[:nBase]); ok {
				snap.RawIdeSessions = append(snap.RawIdeSessions, parsed)
				ideSessSet[sname] = true
			}
		case strings.HasPrefix(ln, panePfx):
			pc := shellutil.SplitPad(ln[len(panePfx):], constants.TmuxSep, 15)
			pr := fleet.ParsePaneRowCols(pc[:13])
			snap.PaneRows = append(snap.PaneRows, pr)
			psess := strings.TrimSpace(pr.Sess)
			pwin := strings.TrimSpace(pr.WinID)
			pid := strings.TrimSpace(pr.PaneID)
			pact := strings.TrimSpace(pr.PaneActive)
			pzoom := strings.TrimSpace(pr.WinZoomed)
			prole := strings.TrimSpace(pr.Role)
			pph := strings.TrimSpace(pr.SwPlacehold)
			powner := strings.TrimSpace(pc[13])
			pdocked := strings.TrimSpace(pc[14])
			if pid != "" {
				paneCallerMap[pid] = paneCaller{psess, powner}
				snap.PaneDockMap[pid] = dock.PaneInfo{
					Sess: psess, WinID: pwin, PaneActive: pact, WinZoomed: pzoom,
					Role: prole, DockedBy: pdocked, Placeholder: pph,
				}
				snap.SessPanes[psess] = append(
					snap.SessPanes[psess],
					dock.SessPaneBrief{PaneID: pid, Role: prole, Placeholder: pph},
				)
				if pact == "1" && pwin != "" {
					snap.WinActivePane[pwin] = pid
				}
			}
		}
	}

	for _, sr := range swRows {
		if sr.isSw == "1" && sr.cl != "" && focusedClients[sr.cl] {
			snap.FocusedSessions[sr.name] = true
		}
	}

	arg := targetArg
	if strings.HasPrefix(arg, "#{") && strings.HasSuffix(arg, "}") {
		arg = ""
	}
	resolvedArg := ""
	if arg != "" {
		if constants.IsSwitcherSessionName(arg) {
			resolvedArg = swDockedMap[arg]
		} else {
			st, err := os.Stat(arg)
			isDir := err == nil && st.IsDir()
			switch {
			case !isDir && shellutil.SanitizeNameToken(arg) == arg:
				resolvedArg = arg
			case snap.AllSessions[arg]:
				resolvedArg = arg
			case isDir:
				absArg, _ := filepath.Abs(arg)
				resolvedArg = hooks.SanitizeSessionName(absArg)
			default:
				resolvedArg = shellutil.SanitizeNameToken(arg)
			}
		}
	}
	if resolvedArg != "" && snap.AllSessions[resolvedArg] {
		snap.OriginSess = resolvedArg
	}

	tmuxEnv := os.Getenv("TMUX")
	tmuxParts := strings.Split(tmuxEnv, ",")
	envSrvPID, envLastSID := "", ""
	if tmuxEnv != "" && len(tmuxParts) >= 3 {
		envSrvPID = tmuxParts[len(tmuxParts)-2]
		envLastSID = strings.TrimPrefix(tmuxParts[len(tmuxParts)-1], "$")
	}

	inferredCur := ""
	if tmuxEnv != "" && len(tmuxParts) >= 3 && (snap.ServerPID == "" || envSrvPID == snap.ServerPID) {
		tmuxPane := os.Getenv("TMUX_PANE")
		candSess, candOwner := "", ""
		if tmuxPane != "" {
			if pc, ok := paneCallerMap[tmuxPane]; ok {
				candSess, candOwner = pc.sess, pc.owner
			}
		} else if envLastSID != "" {
			candSess = sessByID["$"+envLastSID]
		}
		if ideSessSet[candSess] {
			inferredCur = candSess
		} else if constants.IsSwitcherSessionName(candSess) {
			for _, fb := range []string{candOwner, swDockedMap[candSess]} {
				if fb != "" && ideSessSet[fb] {
					inferredCur = fb
					break
				}
			}
		}
	}
	if snap.OriginSess != "" && ideSessSet[snap.OriginSess] {
		snap.CurSess = snap.OriginSess
	} else {
		snap.CurSess = inferredCur
	}

	if tmuxEnv != "" {
		ideCl := strings.TrimSpace(os.Getenv("IDE_CLIENT"))
		chosenCl := ""
		if ideCl != "" && !strings.HasPrefix(ideCl, "#{") {
			chosenCl = ideCl
		} else {
			originOrCur := shellutil.FirstNonEmpty(snap.OriginSess, snap.CurSess)
			if originOrCur != "" {
				bestAct := -1
				for _, cr := range clients {
					if cr.sess == originOrCur && cr.act >= bestAct {
						bestAct = cr.act
						chosenCl = cr.name
					}
				}
			}
			if chosenCl == "" && envLastSID != "" {
				wantSID := "$" + envLastSID
				bestAct2 := -1
				for _, cr := range clients {
					if cr.sid == wantSID && cr.act >= bestAct2 {
						bestAct2 = cr.act
						chosenCl = cr.name
					}
				}
			}
			if chosenCl == "" {
				fb := strings.TrimSpace(tc.Out("display-message", "-p", "#{client_name}"))
				if fb != "" && !strings.HasPrefix(fb, "#{") {
					chosenCl = fb
				}
			}
		}
		snap.ClientName = chosenCl
		if cr, ok := clientsByName[chosenCl]; chosenCl != "" && ok {
			snap.RawCur = cr.sess
			snap.ClientW = cr.w
			snap.ClientH = cr.h
			if cr.sock != "" {
				snap.SockPath = cr.sock
			}
		} else if chosenCl == "" {
			snap.RawCur = shellutil.FirstNonEmpty(snap.OriginSess, tc.Out("display-message", "-p", "#{session_name}"))
		}
		if chosenCl != "" {
			for _, sr := range swRows {
				if sr.isSw == "1" && sr.cl == chosenCl && sr.done != "1" {
					snap.ExistingSw = sr.name
					break
				}
			}
		}
	}
	return snap
}

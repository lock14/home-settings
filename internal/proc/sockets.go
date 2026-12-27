package proc

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/shellutil"
)

func readProcStateAndPPID(procRoot string, pid int) (comm, state string, ppid int) {
	raw, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return "", "", 0
	}
	txt := string(raw)
	lp := strings.IndexByte(txt, '(')
	rp := strings.LastIndexByte(txt, ')')
	if lp < 0 || rp < lp || rp+2 >= len(txt) {
		return "", "", 0
	}
	comm = txt[lp+1 : rp]
	fields := strings.Fields(txt[rp+2:])
	if len(fields) == 0 {
		return comm, "", 0
	}
	state = fields[0]
	if len(fields) >= 2 {
		ppid, _ = strconv.Atoi(fields[1])
	}
	return comm, state, ppid
}

func paneTreeSnapshot(
	procRoot, panePID string,
	maxPIDs int,
	forcePS bool,
) ([]int, map[int]int, map[int]string, map[int]string) {
	root, err := strconv.Atoi(strings.TrimSpace(panePID))
	if err != nil || root <= 0 {
		return nil, nil, nil, nil
	}
	if maxPIDs <= 0 {
		maxPIDs = 64
	}
	parentByPID := make(map[int]int)
	stateByPID := make(map[int]string)
	commByPID := make(map[int]string)

	myPID := strconv.Itoa(os.Getpid())
	hasTaskChildren := false
	if !forcePS {
		if _, err := os.Stat(filepath.Join(procRoot, myPID, "task", myPID, "children")); err == nil {
			hasTaskChildren = true
		} else if procRoot != "/proc" {
			taskPath := filepath.Join(procRoot, strconv.Itoa(root), "task")
			if ents, err := os.ReadDir(taskPath); err == nil && len(ents) > 0 {
				hasTaskChildren = true
			}
		}
	}
	if hasTaskChildren {
		order := []int{root}
		seen := map[int]bool{root: true}
		cm0, st0, _ := readProcStateAndPPID(procRoot, root)
		if cm0 != "" {
			commByPID[root] = cm0
		}
		if st0 != "" {
			stateByPID[root] = st0
		}
		for idx := 0; idx < len(order) && len(order) < maxPIDs; idx++ {
			cur := order[idx]
			taskDir := filepath.Join(procRoot, strconv.Itoa(cur), "task")
			entries, err := os.ReadDir(taskDir)
			if err != nil {
				continue
			}
			var tids []string
			for _, e := range entries {
				tids = append(tids, e.Name())
			}
			sort.Strings(tids)
			for _, tid := range tids {
				raw, err := os.ReadFile(filepath.Join(taskDir, tid, "children"))
				if err != nil {
					continue
				}
				for _, tok := range strings.Fields(string(raw)) {
					cpid, err := strconv.Atoi(tok)
					if err == nil && cpid > 0 && !seen[cpid] {
						seen[cpid] = true
						parentByPID[cpid] = cur
						cmc, stc, _ := readProcStateAndPPID(procRoot, cpid)
						if cmc != "" {
							commByPID[cpid] = cmc
						}
						if stc != "" {
							stateByPID[cpid] = stc
						}
						order = append(order, cpid)
						if len(order) >= maxPIDs {
							break
						}
					}
				}
				if len(order) >= maxPIDs {
					break
				}
			}
		}
		return order, parentByPID, stateByPID, commByPID
	}

	childrenByPPID := make(map[int][]int)
	if !forcePS {
		if _, err := os.Stat(filepath.Join(procRoot, "stat")); err == nil {
			if entries, err := os.ReadDir(procRoot); err == nil {
				for _, ent := range entries {
					if !isDigits(ent.Name()) {
						continue
					}
					cpid, _ := strconv.Atoi(ent.Name())
					cm, st, ppid := readProcStateAndPPID(procRoot, cpid)
					if cm != "" {
						commByPID[cpid] = cm
					}
					if st != "" {
						stateByPID[cpid] = st
					}
					if ppid > 0 {
						childrenByPPID[ppid] = append(childrenByPPID[ppid], cpid)
					}
				}
			}
		}
	}

	if len(childrenByPPID) == 0 {
		psBin := envpath.WhichExecutable("ps")
		if psBin == "" {
			psBin = "/bin/ps"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, psBin, "-eo", "pid=,ppid=,stat=,comm=")
		var out bytes.Buffer
		cmd.Stdout = &out
		if cmd.Run() != nil || out.Len() == 0 {
			out.Reset()
			cmd2 := exec.CommandContext(ctx, psBin, "-eo", "pid=,ppid=")
			cmd2.Stdout = &out
			_ = cmd2.Run()
		}
		for _, ln := range strings.Split(out.String(), "\n") {
			fields := strings.Fields(ln)
			if len(fields) >= 2 {
				cpid, err1 := strconv.Atoi(fields[0])
				ppid, err2 := strconv.Atoi(fields[1])
				if err1 == nil && err2 == nil {
					childrenByPPID[ppid] = append(childrenByPPID[ppid], cpid)
					if len(fields) >= 3 {
						stateByPID[cpid] = fields[2]
					}
					if len(fields) >= 4 {
						commByPID[cpid] = filepath.Base(fields[3])
					}
				}
			}
		}
	}

	order := []int{root}
	seen := map[int]bool{root: true}
	for idx := 0; idx < len(order) && len(order) < maxPIDs; idx++ {
		cur := order[idx]
		kids := childrenByPPID[cur]
		sort.Ints(kids)
		for _, cpid := range kids {
			if cpid > 0 && !seen[cpid] {
				seen[cpid] = true
				parentByPID[cpid] = cur
				order = append(order, cpid)
				if len(order) >= maxPIDs {
					break
				}
			}
		}
	}
	return order, parentByPID, stateByPID, commByPID
}

// PaneTreePIDs returns [root_pid, ...] in breadth-first descendant order.
func PaneTreePIDs(panePID string, maxPIDs int) []int {
	order, _, _, _ := paneTreeSnapshot("/proc", panePID, maxPIDs, false)
	return order
}

type nvimArgvInfo struct {
	headless    bool
	listenPaths []string
}

func parseNvimArgvFlags(args []string) nvimArgvInfo {
	var info nvimArgvInfo
	for _, a := range args {
		if a == "--headless" {
			info.headless = true
			break
		}
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if a == "--listen" && i+1 < len(args) {
			if v := strings.TrimSpace(args[i+1]); strings.HasPrefix(v, "/") {
				info.listenPaths = append(info.listenPaths, v)
			}
			i++
		} else if strings.HasPrefix(a, "--listen=") {
			if v := strings.TrimSpace(a[9:]); strings.HasPrefix(v, "/") {
				info.listenPaths = append(info.listenPaths, v)
			}
		}
	}
	return info
}

func readProcNvimCmdline(procRoot string, pid int) (nvimArgvInfo, bool) {
	raw, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return nvimArgvInfo{}, false
	}
	if len(raw) == 0 {
		return nvimArgvInfo{}, true
	}
	var args []string
	for _, tok := range bytes.Split(raw, []byte{0}) {
		if len(tok) > 0 {
			args = append(args, string(tok))
		}
	}
	return parseNvimArgvFlags(args), true
}

func readProcNvimEnv(procRoot string, pid int) (listenAddr, xdgRT, tmpdir string) {
	raw, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "environ"))
	if err != nil {
		return "", "", ""
	}
	for _, entry := range bytes.Split(raw, []byte{0}) {
		switch {
		case bytes.HasPrefix(entry, []byte("NVIM_LISTEN_ADDRESS=")):
			listenAddr = strings.TrimSpace(string(entry[20:]))
		case bytes.HasPrefix(entry, []byte("XDG_RUNTIME_DIR=")):
			xdgRT = strings.TrimSpace(string(entry[16:]))
		case bytes.HasPrefix(entry, []byte("TMPDIR=")):
			tmpdir = strings.TrimSpace(string(entry[7:]))
		}
	}
	return listenAddr, xdgRT, tmpdir
}

func psBatchNvimCmdlines(pids []int) map[int]nvimArgvInfo {
	out := make(map[int]nvimArgvInfo)
	if len(pids) == 0 {
		return out
	}
	psBin := envpath.WhichExecutable("ps")
	if psBin == "" {
		psBin = "/bin/ps"
	}
	parts := make([]string, len(pids))
	for i, p := range pids {
		parts[i] = strconv.Itoa(p)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, psBin, "-ww", "-o", "pid=,args=", "-p", strings.Join(parts, ","))
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if cmd.Run() != nil {
		return out
	}
	for _, ln := range strings.Split(stdout.String(), "\n") {
		trimmed := strings.TrimSpace(ln)
		if trimmed == "" {
			continue
		}
		sp := strings.IndexAny(trimmed, " \t")
		if sp <= 0 {
			continue
		}
		pid, err := strconv.Atoi(trimmed[:sp])
		if err != nil {
			continue
		}
		argv := shellutil.SplitShellWords(strings.TrimSpace(trimmed[sp+1:]))
		out[pid] = parseNvimArgvFlags(argv)
	}
	return out
}

func isStoppedOrZombie(st string) bool {
	return len(st) > 0 && (st[0] == 'T' || st[0] == 't' || st[0] == 'Z' || st[0] == 'X')
}

func isNvimCommName(comm string) bool {
	base := filepath.Base(comm)
	return base == "nvim" || strings.HasPrefix(base, "nvim.") || strings.HasPrefix(base, "nvim-")
}

// DiscoverPaneNvimSockets finds live ephemeral Neovim sockets belonging to panePID's tree.
func DiscoverPaneNvimSockets(panePID, sockHint string) []string {
	return discoverPaneNvimSocketsIn("/proc", "/proc/net/unix", panePID, sockHint)
}

func discoverPaneNvimSocketsIn(procRoot, netUnixPath, panePID, sockHint string) []string {
	rawPIDs, parentByPID, stateByPID, commByPID := paneTreeSnapshot(procRoot, panePID, 64, false)
	if len(rawPIDs) == 0 {
		return nil
	}

	type candEntry struct {
		stopped int
		bfsIdx  int
		pid     int
	}
	var cands []candEntry
	for idx, cpid := range rawPIDs {
		if isStoppedOrZombie(stateByPID[cpid]) {
			continue
		}
		stoppedAnc := false
		nestedUnderNvim := false
		immParent := parentByPID[cpid]
		anc := immParent
		seenAnc := map[int]bool{}
		for anc > 0 && !seenAnc[anc] {
			seenAnc[anc] = true
			if isStoppedOrZombie(stateByPID[anc]) {
				stoppedAnc = true
			}
			if anc != immParent && isNvimCommName(commByPID[anc]) {
				nestedUnderNvim = true
				break
			}
			anc = parentByPID[anc]
		}
		if nestedUnderNvim {
			continue
		}
		sf := 0
		if stoppedAnc {
			sf = 1
		}
		cands = append(cands, candEntry{stopped: sf, bfsIdx: idx, pid: cpid})
	}
	if len(cands) == 0 {
		return nil
	}

	cmdlineByPID := make(map[int]nvimArgvInfo, len(cands))
	var needPS []int
	for _, c := range cands {
		if info, ok := readProcNvimCmdline(procRoot, c.pid); ok {
			cmdlineByPID[c.pid] = info
		} else if procRoot == "/proc" {
			needPS = append(needPS, c.pid)
		}
	}
	if len(needPS) > 0 {
		for pid, info := range psBatchNvimCmdlines(needPS) {
			cmdlineByPID[pid] = info
		}
	}

	sort.Slice(cands, func(i, j int) bool {
		hi := 0
		if cmdlineByPID[cands[i].pid].headless {
			hi = 1
		}
		hj := 0
		if cmdlineByPID[cands[j].pid].headless {
			hj = 1
		}
		if hi != hj {
			return hi < hj
		}
		if cands[i].stopped != cands[j].stopped {
			return cands[i].stopped < cands[j].stopped
		}
		return cands[i].bfsIdx < cands[j].bfsIdx
	})
	pids := make([]int, len(cands))
	for i, c := range cands {
		pids[i] = c.pid
	}

	uid, okUID := envpath.CurrentUID()
	nvimUser := strings.TrimSpace(os.Getenv("USER"))
	if nvimUser == "" {
		if u, err := user.Current(); err == nil {
			nvimUser = u.Username
		}
	}

	var exclAbs, exclReal string
	type devIno struct{ dev, ino uint64 }
	var exclIno *devIno
	if sockHint != "" {
		exclAbs, _ = filepath.Abs(sockHint)
		if rp, err := filepath.EvalSymlinks(sockHint); err == nil {
			exclReal = rp
		} else {
			exclReal = exclAbs
		}
		if st, err := os.Stat(sockHint); err == nil {
			if sys, ok := st.Sys().(*syscall.Stat_t); ok {
				exclIno = &devIno{dev: uint64(sys.Dev), ino: uint64(sys.Ino)}
			}
		}
	}
	sockDir := ""
	sockRealDir := ""
	if exclAbs != "" {
		sockDir = filepath.Dir(exclAbs)
	}
	if exclReal != "" {
		sockRealDir = filepath.Dir(exclReal)
	}
	envXDGRT := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR"))
	envTmp := strings.TrimSpace(os.Getenv("TMPDIR"))
	runUIDDir := ""
	if okUID {
		runUIDDir = fmt.Sprintf("/run/user/%d", uid)
	}

	var found []string
	seenPaths := make(map[string]bool)
	seenInodes := make(map[devIno]bool)

	accept := func(candRaw string) {
		if candRaw == "" || strings.ContainsRune(filepath.Base(candRaw), ':') {
			return
		}
		candAbs, _ := filepath.Abs(candRaw)
		candReal := candAbs
		if rp, err := filepath.EvalSymlinks(candRaw); err == nil {
			candReal = rp
		}
		if candAbs == exclAbs || candAbs == exclReal || candReal == exclAbs || candReal == exclReal {
			return
		}
		if seenPaths[candReal] || seenPaths[candAbs] {
			return
		}
		st, err := os.Stat(candRaw)
		if err != nil || st.Mode()&os.ModeSocket == 0 {
			return
		}
		if sys, ok := st.Sys().(*syscall.Stat_t); ok {
			if !okUID || sys.Uid != uid {
				return
			}
			key := devIno{dev: uint64(sys.Dev), ino: uint64(sys.Ino)}
			if exclIno != nil && *exclIno == key {
				return
			}
			if seenInodes[key] {
				return
			}
			if !envpath.IsLiveSocket(candRaw) {
				return
			}
			seenInodes[key] = true
		} else if !envpath.IsLiveSocket(candRaw) {
			return
		}
		seenPaths[candReal] = true
		seenPaths[candAbs] = true
		found = append(found, candRaw)
	}

	for _, cpid := range pids {
		for _, lp := range cmdlineByPID[cpid].listenPaths {
			accept(lp)
		}
		procListen, procXDGRT, procTmp := readProcNvimEnv(procRoot, cpid)
		if strings.HasPrefix(procListen, "/") {
			accept(procListen)
		}
		seenRT := make(map[string]bool)
		for _, rtD := range []string{procXDGRT, sockDir, sockRealDir, envXDGRT, runUIDDir} {
			if rtD == "" {
				continue
			}
			rtReal := rtD
			if rp, err := filepath.EvalSymlinks(rtD); err == nil {
				rtReal = rp
			}
			if seenRT[rtReal] {
				continue
			}
			if st, err := os.Stat(rtD); err != nil || !st.IsDir() {
				continue
			}
			seenRT[rtReal] = true
			matches, _ := filepath.Glob(filepath.Join(rtD, fmt.Sprintf("nvim.%d.*", cpid)))
			sort.Strings(matches)
			for _, m := range matches {
				accept(m)
			}
		}

		seenTmp := make(map[string]bool)
		for _, tmpD := range []string{procTmp, sockDir, sockRealDir, envTmp, os.TempDir(), "/tmp"} {
			if tmpD == "" {
				continue
			}
			tmpReal := tmpD
			if rp, err := filepath.EvalSymlinks(tmpD); err == nil {
				tmpReal = rp
			}
			if seenTmp[tmpReal] {
				continue
			}
			if st, err := os.Stat(tmpD); err != nil || !st.IsDir() {
				continue
			}
			seenTmp[tmpReal] = true
			matches, _ := filepath.Glob(filepath.Join(tmpD, fmt.Sprintf("nvim.%d.*", cpid)))
			sort.Strings(matches)
			for _, m := range matches {
				accept(m)
			}
			if nvimUser != "" {
				uDir := filepath.Join(tmpD, "nvim."+nvimUser)
				if st, err := os.Stat(uDir); err == nil && st.IsDir() {
					for _, pat := range []string{fmt.Sprintf("nvim.%d.*", cpid), fmt.Sprintf("*/nvim.%d.*", cpid)} {
						um, _ := filepath.Glob(filepath.Join(uDir, pat))
						sort.Strings(um)
						for _, m := range um {
							accept(m)
						}
					}
				}
			}
		}
	}

	if len(found) == 0 && netUnixPath != "" {
		if raw, err := os.ReadFile(netUnixPath); err == nil {
			pidSet := make(map[int]bool, len(pids))
			for _, p := range pids {
				pidSet[p] = true
			}
			byPID := make(map[int][]string)
			for _, ln := range strings.Split(string(raw), "\n") {
				if !strings.Contains(ln, "nvim.") {
					continue
				}
				fields := strings.Fields(ln)
				if len(fields) == 0 {
					continue
				}
				spath := fields[len(fields)-1]
				if !strings.HasPrefix(spath, "/") {
					continue
				}
				bname := filepath.Base(spath)
				if strings.HasPrefix(bname, "nvim.") {
					bparts := strings.Split(bname, ".")
					if len(bparts) >= 3 {
						if mpid, err := strconv.Atoi(bparts[1]); err == nil && pidSet[mpid] {
							byPID[mpid] = append(byPID[mpid], spath)
						}
					}
				}
			}
			for _, cpid := range pids {
				list := byPID[cpid]
				sort.Strings(list)
				for _, sp := range list {
					accept(sp)
				}
			}
		}
	}
	return found
}

package fleet

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	hookNotifTypeRe      = regexp.MustCompile(`"(?:notification_type|type)"\s*:\s*"([^"\\]+)"`)
	hookConvIDRe         = regexp.MustCompile(`"(?:conversationId|conversation_id)"\s*:\s*"([^"\\]+)"`)
	hookParentConvRe     = regexp.MustCompile(`"(?:parentConversationId|parent_conversation_id)"\s*:\s*"([^"\\]+)"`)
	hookRootConvRe       = regexp.MustCompile(`"(?:rootConversationId|root_conversation_id)"\s*:\s*"([^"\\]+)"`)
	hookBattleModeRe     = regexp.MustCompile(`"(?:isBattleMode|is_battle_mode)"\s*:\s*true\b`)
	hookFullyIdleFalseRe = regexp.MustCompile(`"fullyIdle"\s*:\s*false\b`)
	hookFullyIdleTrueRe  = regexp.MustCompile(`"fullyIdle"\s*:\s*true\b`)
	hookTermReasonRe     = regexp.MustCompile(`"terminationReason"\s*:\s*"([^"\\]+)"`)
	hookErrorFieldRe     = regexp.MustCompile(`"error"\s*:\s*"((?:[^"\\]|\\.)*)"`)
	hookMsgFieldRes      = []*regexp.Regexp{
		regexp.MustCompile(`"message"\s*:\s*"((?:[^"\\]|\\.)*)"`),
		regexp.MustCompile(`"last-assistant-message"\s*:\s*"((?:[^"\\]|\\.)*)"`),
		regexp.MustCompile(`"last_assistant_message"\s*:\s*"((?:[^"\\]|\\.)*)"`),
		regexp.MustCompile(`"summary"\s*:\s*"((?:[^"\\]|\\.)*)"`),
		regexp.MustCompile(`"title"\s*:\s*"((?:[^"\\]|\\.)*)"`),
		hookErrorFieldRe,
	}
	hookDataPathRe = regexp.MustCompile(`"(?:transcriptPath|artifactDirectoryPath)"\s*:\s*"((?:[^"\\]|\\.)+)"`)
	quotaDirectRe  = regexp.MustCompile(
		`(?i)RESOURCE_EXHAUSTED|QUOTA_EXHAUSTED|Too\s+Many\s+Requests|` +
			`(?:HTTP(?:/\d(?:\.\d)?)?|code|status|error)\s*[:="']*\s*429\b`,
	)
	quota429Re  = regexp.MustCompile(`\b429\b`)
	quotaWordRe = regexp.MustCompile(
		`(?i)quota|rate[\s_-]*limit|capacity|exhausted|resets?\s+in|reset\s+after`,
	)
)

// HookEvent represents parsed hook JSON metadata from stdin or CLI args.
type HookEvent struct {
	HasPayload        bool
	NotifType         string
	Msg               string
	ConversationID    string
	IsChild           bool
	FullyIdle         *bool
	TerminationReason string
	IsQuotaError      bool
	AppDataDir        string
}

func extractAppDataDirFromPath(rawPath, convID string) string {
	s := strings.TrimSpace(rawPath)
	if s == "" {
		return ""
	}
	norm := strings.ReplaceAll(s, "\\", "/")
	if convID != "" {
		marker := "/brain/" + convID
		if idx := strings.Index(norm, marker); idx > 0 {
			end := idx + len(marker)
			if end == len(norm) || norm[end] == '/' {
				return norm[:idx]
			}
		}
	}
	if idx := strings.Index(norm, "/brain/"); idx > 0 {
		return norm[:idx]
	}
	return ""
}

func isQuotaErrorText(errText string) bool {
	if quotaDirectRe.MatchString(errText) {
		return true
	}
	return quota429Re.MatchString(errText) && quotaWordRe.MatchString(errText)
}

func truncateMsg200(val string) string {
	cleaned := strings.Join(strings.Fields(val), " ")
	runes := []rune(cleaned)
	if len(runes) > 200 {
		return string(runes[:199]) + "…"
	}
	return cleaned
}

// ParseHookEvent parses JSON hook payloads (with regex fallback for truncated payloads).
func ParseHookEvent(stdinRaw string, jsonArgs []string) HookEvent {
	var ev HookEvent
	var parentConvID, rootConvID, errText string
	isBattle := false

	candidates := append([]string{}, jsonArgs...)
	if s := strings.TrimSpace(stdinRaw); s != "" {
		candidates = append(candidates, s)
	}
	for _, raw := range candidates {
		s := strings.TrimSpace(raw)
		if !strings.HasPrefix(s, "{") {
			continue
		}
		ev.HasPayload = true
		var obj map[string]any
		if strings.HasSuffix(s, "}") {
			_ = json.Unmarshal([]byte(s), &obj)
		}
		if obj != nil {
			strField := func(keys ...string) string {
				for _, k := range keys {
					if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
						return strings.TrimSpace(v)
					}
				}
				return ""
			}
			if ev.ConversationID == "" {
				ev.ConversationID = strField("conversationId", "conversation_id")
			}
			if parentConvID == "" {
				parentConvID = strField("parentConversationId", "parent_conversation_id")
			}
			if rootConvID == "" {
				rootConvID = strField("rootConversationId", "root_conversation_id")
			}
			if b, ok := obj["isBattleMode"].(bool); ok && b {
				isBattle = true
			}
			if b, ok := obj["is_battle_mode"].(bool); ok && b {
				isBattle = true
			}
			if ev.FullyIdle == nil {
				if b, ok := obj["fullyIdle"].(bool); ok {
					v := b
					ev.FullyIdle = &v
				}
			}
			if ev.TerminationReason == "" {
				if tr := strField("terminationReason"); tr != "" {
					ev.TerminationReason = strings.ToUpper(tr)
				}
			}
			if errText == "" {
				errText = strField("error")
			}
			if ev.AppDataDir == "" {
				for _, pk := range []string{"transcriptPath", "artifactDirectoryPath"} {
					if pv := strField(pk); pv != "" {
						if cand := extractAppDataDirFromPath(pv, ev.ConversationID); cand != "" {
							ev.AppDataDir = cand
							break
						}
					}
				}
			}
			if ev.NotifType == "" {
				if nt := strField("notification_type", "type"); nt != "" {
					ev.NotifType = strings.ToLower(nt)
				} else if ev.TerminationReason == "USER_CANCELED" {
					ev.NotifType = "user_canceled"
				}
			}
			if ev.Msg == "" {
				mv := strField(
					"message", "last-assistant-message", "last_assistant_message",
					"summary", "title", "error",
				)
				if mv != "" {
					ev.Msg = truncateMsg200(mv)
				}
			}
		} else {
			if ev.ConversationID == "" {
				if m := hookConvIDRe.FindStringSubmatch(s); len(m) > 1 {
					ev.ConversationID = strings.TrimSpace(m[1])
				}
			}
			if parentConvID == "" {
				if m := hookParentConvRe.FindStringSubmatch(s); len(m) > 1 {
					parentConvID = strings.TrimSpace(m[1])
				}
			}
			if rootConvID == "" {
				if m := hookRootConvRe.FindStringSubmatch(s); len(m) > 1 {
					rootConvID = strings.TrimSpace(m[1])
				}
			}
			if hookBattleModeRe.MatchString(s) {
				isBattle = true
			}
			if ev.FullyIdle == nil {
				if hookFullyIdleFalseRe.MatchString(s) {
					v := false
					ev.FullyIdle = &v
				} else if hookFullyIdleTrueRe.MatchString(s) {
					v := true
					ev.FullyIdle = &v
				}
			}
			if ev.TerminationReason == "" {
				if m := hookTermReasonRe.FindStringSubmatch(s); len(m) > 1 {
					ev.TerminationReason = strings.ToUpper(strings.TrimSpace(m[1]))
				}
			}
			if errText == "" {
				if m := hookErrorFieldRe.FindStringSubmatch(s); len(m) > 1 {
					errText = strings.TrimSpace(m[1])
				}
			}
			if ev.AppDataDir == "" {
				if m := hookDataPathRe.FindStringSubmatch(s); len(m) > 1 {
					ev.AppDataDir = extractAppDataDirFromPath(m[1], ev.ConversationID)
				}
			}
			if ev.NotifType == "" {
				if m := hookNotifTypeRe.FindStringSubmatch(s); len(m) > 1 && strings.TrimSpace(m[1]) != "" {
					ev.NotifType = strings.ToLower(strings.TrimSpace(m[1]))
				} else if ev.TerminationReason == "USER_CANCELED" ||
					(strings.Contains(s, `"terminationReason"`) && strings.Contains(s, "USER_CANCELED")) {
					ev.NotifType = "user_canceled"
				}
			}
			if ev.Msg == "" {
				for _, re := range hookMsgFieldRes {
					if m := re.FindStringSubmatch(s); len(m) > 1 && strings.TrimSpace(m[1]) != "" {
						ev.Msg = truncateMsg200(m[1])
						break
					}
				}
			}
		}
	}
	if ev.AppDataDir == "" {
		ev.AppDataDir = strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR"))
	}
	ev.IsChild = parentConvID != "" || isBattle ||
		(rootConvID != "" && ev.ConversationID != "" && rootConvID != ev.ConversationID)
	ev.IsQuotaError = ev.TerminationReason == "ERROR" && errText != "" && isQuotaErrorText(errText)
	return ev
}

// DrainHookStdin reads non-TTY hook JSON from r with tight timeouts matching fleet.py.
func DrainHookStdin(f *os.File) string {
	if f == nil {
		return ""
	}
	st, err := f.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice != 0 {
		return ""
	}
	return drainReaderWithTimeout(f, 1048576, 16777216, 65536)
}

func drainReaderWithTimeout(r io.Reader, maxKeep, maxDrain, tailKeep int) string {
	type readRes struct {
		data []byte
		eof  bool
	}
	ch := make(chan readRes, 1)
	stop := make(chan struct{})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		buf := make([]byte, 65536)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				select {
				case ch <- readRes{data: cp}:
				case <-stop:
					return
				}
			}
			if err != nil {
				select {
				case ch <- readRes{eof: true}:
				case <-stop:
				}
				return
			}
		}
	}()
	defer func() {
		close(stop)
		if dl, ok := r.(interface{ SetReadDeadline(time.Time) error }); ok {
			if dl.SetReadDeadline(time.Now()) == nil {
				<-readerDone
			}
		}
	}()

	var head []byte
	var tail []byte
	drained := 0
	startedJSON, endedJSON := false, false
	timeout := 20 * time.Millisecond
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for drained < maxDrain {
		select {
		case res := <-ch:
			if res.eof {
				goto done
			}
			data := res.data
			if drained == 0 {
				startedJSON = strings.HasPrefix(strings.TrimLeft(string(data), " \t\r\n"), "{")
			}
			drained += len(data)
			if trimmed := strings.TrimRight(string(data), " \t\r\n"); trimmed != "" {
				endedJSON = strings.HasSuffix(trimmed, "}")
			}
			if len(head) < maxKeep {
				take := maxKeep - len(head)
				if take > len(data) {
					take = len(data)
				}
				head = append(head, data[:take]...)
				rem := data[take:]
				if len(rem) > 0 && tailKeep > 0 {
					tail = appendTail(tail, rem, tailKeep)
				}
			} else if tailKeep > 0 {
				tail = appendTail(tail, data, tailKeep)
			}
			if startedJSON && !endedJSON {
				timeout = 50 * time.Millisecond
			} else {
				timeout = 5 * time.Millisecond
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(timeout)
		case <-timer.C:
			goto done
		}
	}
done:
	if len(head) == 0 {
		return ""
	}
	if len(tail) > 0 {
		return string(head) + "\n" + string(tail)
	}
	return string(head)
}

func appendTail(tail, data []byte, maxKeep int) []byte {
	if len(data) >= maxKeep {
		return append(tail[:0], data[len(data)-maxKeep:]...)
	}
	tail = append(tail, data...)
	if len(tail) > maxKeep {
		tail = append(tail[:0], tail[len(tail)-maxKeep:]...)
	}
	return tail
}

func ancestorPresenceLockIDs(presenceDir, procRoot string) (map[string]bool, bool) {
	if st, err := os.Stat(procRoot); err != nil || !st.IsDir() {
		return nil, false
	}
	absDir, _ := filepath.Abs(presenceDir)
	realDir := absDir
	if rp, err := filepath.EvalSymlinks(presenceDir); err == nil {
		realDir = rp
	}
	prefixes := []string{strings.TrimRight(absDir, "/") + "/"}
	if rp := strings.TrimRight(realDir, "/") + "/"; rp != prefixes[0] {
		prefixes = append(prefixes, rp)
	}

	held := make(map[string]bool)
	cur := os.Getpid()
	seen := make(map[int]bool)
	for step := 0; step < 16 && cur > 1 && !seen[cur]; step++ {
		seen[cur] = true
		fdDir := filepath.Join(procRoot, strconv.Itoa(cur), "fd")
		if entries, err := os.ReadDir(fdDir); err == nil {
			for _, ent := range entries {
				tgt, err := os.Readlink(filepath.Join(fdDir, ent.Name()))
				if err != nil {
					continue
				}
				tgt = strings.TrimSuffix(tgt, " (deleted)")
				if !strings.HasSuffix(tgt, ".lock") {
					continue
				}
				for _, pfx := range prefixes {
					if strings.HasPrefix(tgt, pfx) {
						rem := tgt[len(pfx):]
						if !strings.ContainsRune(rem, '/') && len(rem) > 5 {
							held[rem[:len(rem)-5]] = true
							break
						}
					}
				}
			}
		}
		raw, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(cur), "stat"))
		if err != nil {
			break
		}
		txt := string(raw)
		rp := strings.LastIndexByte(txt, ')')
		if rp < 0 || rp+2 >= len(txt) {
			break
		}
		fields := strings.Fields(txt[rp+2:])
		if len(fields) < 2 {
			break
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil {
			break
		}
		cur = ppid
	}
	return held, true
}

func isPresenceLockHeld(lockPath string) bool {
	f, err := os.Open(lockPath)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	if err != nil {
		return errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EACCES)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// IsNonForegroundConversation returns true when convID is not held by the active TUI process.
func IsNonForegroundConversation(convID, appDataDir string) bool {
	if convID == "" || appDataDir == "" || strings.ContainsAny(convID, `/\`) || strings.Contains(convID, "..") {
		return false
	}
	presenceDir := filepath.Join(appDataDir, "presence")
	if st, err := os.Stat(presenceDir); err != nil || !st.IsDir() {
		return false
	}
	procRoot := os.Getenv("IDE_PROC_ROOT")
	if procRoot == "" {
		procRoot = "/proc"
	}
	if ancHeld, ok := ancestorPresenceLockIDs(presenceDir, procRoot); ok && len(ancHeld) > 0 {
		return !ancHeld[convID]
	}
	return !isPresenceLockHeld(filepath.Join(presenceDir, convID+".lock"))
}

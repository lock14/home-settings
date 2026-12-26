package launcher

import (
	"bytes"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lock14/home-settings/internal/tty"
)

func parseCSIRune(raw string) rune {
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || v < 0 || v > unicode.MaxRune {
		return 0
	}
	return rune(v)
}

// DecodeCSIUOrModOther decodes Kitty CSI-u (<cp>;<mod>u) and xterm modifyOtherKeys (27;<mod>;<cp>~).
func DecodeCSIUOrModOther(s string) (kind, text string, ok bool) {
	var cp rune
	var mod int
	if m := csiURe.FindStringSubmatch(s); m != nil {
		cp = parseCSIRune(m[1])
		mod = 1
		if m[2] != "" {
			mod, _ = strconv.Atoi(m[2])
		}
	} else if m := modOtherRe.FindStringSubmatch(s); m != nil {
		mod, _ = strconv.Atoi(m[1])
		cp = parseCSIRune(m[2])
	} else {
		return "", "", false
	}

	switch mod {
	case 1:
		switch {
		case cp == 27:
			return "esc", "", true
		case cp == 13 || cp == 10:
			return "enter", "", true
		case cp == 9:
			return "tab", "", true
		case cp == 127 || cp == 8:
			return "backspace", "", true
		case cp >= 32 && cp < 127:
			return "text", string(cp), true
		default:
			return "noop", "", true
		}
	case 2:
		switch {
		case cp == 9:
			return "shift-tab", "", true
		case cp == 13 || cp == 10:
			return "enter", "", true
		case cp >= 32 && cp < 127:
			return "text", string(cp), true
		default:
			return "noop", "", true
		}
	case 3:
		switch {
		case cp == 127 || cp == 8:
			return "kill-word", "", true
		case cp == 'b' || cp == 'B':
			return "word-left", "", true
		case cp == 'f' || cp == 'F':
			return "word-right", "", true
		case cp >= 33 && cp < 127:
			return "alt-" + strings.ToLower(string(cp)), "", true
		}
	}
	return "noop", "", true
}

func readOneByte(fd int) (byte, bool) {
	var b [1]byte
	for {
		n, err := syscall.Read(fd, b[:])
		if err == syscall.EINTR {
			continue
		}
		if err != nil || n <= 0 {
			return 0, false
		}
		return b[0], true
	}
}

// ReadTTYKey reads one logical key event (kind, text) from raw TTY fd.
func ReadTTYKey(fd int) (string, string) {
	b0, ok := readOneByte(fd)
	if !ok {
		return "eof", ""
	}
	if b0 == 0x1b {
		if !tty.WaitReadable(fd, 30*time.Millisecond) {
			return "esc", ""
		}
		b1, ok := readOneByte(fd)
		if !ok {
			return "esc", ""
		}
		if b1 == '[' {
			var seq []byte
			for len(seq) < 24 {
				if !tty.WaitReadable(fd, 20*time.Millisecond) {
					break
				}
				ch, ok := readOneByte(fd)
				if !ok {
					break
				}
				seq = append(seq, ch)
				if ch >= 0x40 && ch <= 0x7E {
					break
				}
			}
			s := string(seq)
			switch s {
			case "D":
				return "left", ""
			case "C":
				return "right", ""
			case "1;3D", "1;5D":
				return "word-left", ""
			case "1;3C", "1;5C":
				return "word-right", ""
			case "A":
				return "up", ""
			case "B":
				return "down", ""
			case "H", "1~", "7~":
				return "home", ""
			case "F", "4~", "8~":
				return "end", ""
			case "3~":
				return "delete", ""
			case "Z":
				return "shift-tab", ""
			case "200~":
				var pasted []byte
				endSeq := []byte("\x1b[201~")
				for len(pasted) < 4096 {
					if !tty.WaitReadable(fd, 30*time.Millisecond) {
						break
					}
					pch, ok := readOneByte(fd)
					if !ok {
						break
					}
					pasted = append(pasted, pch)
					if bytes.HasSuffix(pasted, endSeq) {
						pasted = pasted[:len(pasted)-len(endSeq)]
						break
					}
				}
				var clean strings.Builder
				for _, r := range string(pasted) {
					if r >= 32 && r != 127 && r != utf8.RuneError {
						clean.WriteRune(r)
					}
				}
				return "text", clean.String()
			}
			if k, t, matched := DecodeCSIUOrModOther(s); matched {
				return k, t
			}
			return "noop", ""
		}
		if b1 == 'O' {
			if tty.WaitReadable(fd, 15*time.Millisecond) {
				b2, ok := readOneByte(fd)
				if ok {
					switch b2 {
					case 'H':
						return "home", ""
					case 'F':
						return "end", ""
					case 'A':
						return "up", ""
					case 'B':
						return "down", ""
					case 'C':
						return "right", ""
					case 'D':
						return "left", ""
					}
				}
			}
			return "noop", ""
		}
		switch b1 {
		case 0x7f, 0x08:
			return "kill-word", ""
		case 'b':
			return "word-left", ""
		case 'f':
			return "word-right", ""
		}
		r1 := rune(b1)
		if unicode.IsLetter(r1) || unicode.IsDigit(r1) || r1 == '?' {
			return "alt-" + strings.ToLower(string(r1)), ""
		}
		return "noop", ""
	}

	switch b0 {
	case 13, 10:
		return "enter", ""
	case 9:
		return "tab", ""
	case 127, 8:
		return "backspace", ""
	case 3:
		return "ctrl-c", ""
	case 4:
		return "ctrl-d", ""
	case 1:
		return "home", ""
	case 5:
		return "end", ""
	case 2:
		return "left", ""
	case 6:
		return "right", ""
	case 11:
		return "kill-eol", ""
	case 21:
		return "kill-bol", ""
	case 23:
		return "kill-word", ""
	case 14:
		return "down", ""
	case 16:
		return "up", ""
	}
	if b0 < 32 {
		return "noop", ""
	}

	buf := []byte{b0}
	need := 0
	switch {
	case (b0 & 0xE0) == 0xC0:
		need = 1
	case (b0 & 0xF0) == 0xE0:
		need = 2
	case (b0 & 0xF8) == 0xF0:
		need = 3
	}
	for i := 0; i < need; i++ {
		if !tty.WaitReadable(fd, 20*time.Millisecond) {
			break
		}
		nxt, ok := readOneByte(fd)
		if !ok {
			break
		}
		buf = append(buf, nxt)
	}
	if !utf8.Valid(buf) {
		return "noop", ""
	}
	s := string(buf)
	if s == "" {
		return "noop", ""
	}
	return "text", s
}

func isWordSep(r rune) bool {
	return r == ' ' || r == '/' || r == '-' || r == '_'
}

// DeletePrevWord deletes the word immediately left of cursor and returns the updated slice and cursor.
func DeletePrevWord(chars []rune, cursor int) ([]rune, int) {
	i := cursor
	for i > 0 && isWordSep(chars[i-1]) {
		i--
	}
	for i > 0 && !isWordSep(chars[i-1]) {
		i--
	}
	out := make([]rune, 0, i+(len(chars)-cursor))
	out = append(out, chars[:i]...)
	out = append(out, chars[cursor:]...)
	return out, i
}

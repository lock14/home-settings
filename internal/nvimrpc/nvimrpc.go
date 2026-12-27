// Package nvimrpc implements a zero-dependency AF_UNIX MsgPack-RPC client for
// communicating with Neovim Editor server sockets.
package nvimrpc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lock14/home-settings/internal/envpath"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	maxMsgPackDepth   = 32
	maxMsgPackBufSize = 16 << 20
)

// Status classifies the outcome of a direct Neovim socket RPC call.
type Status string

// Direct Neovim MsgPack-RPC status outcomes.
const (
	StatusOK      Status = "ok"
	StatusConnErr Status = "conn_err"
	StatusRPCErr  Status = "rpc_err"
)

var errIncompleteMsgPack = errors.New("incomplete msgpack frame")

// EncodeStr encodes a UTF-8 string into canonical MsgPack bytes.
func EncodeStr(text string) []byte {
	n := len(text)
	switch {
	case n <= 31:
		var hdr [1]byte
		hdr[0] = byte(0xA0 | n)
		return append(hdr[:], text...)
	case n <= 0xFF:
		var hdr [2]byte
		hdr[0] = 0xD9
		hdr[1] = byte(n)
		return append(hdr[:], text...)
	case n <= 0xFFFF:
		var hdr [3]byte
		hdr[0] = 0xDA
		binary.BigEndian.PutUint16(hdr[1:3], uint16(n))
		return append(hdr[:], text...)
	default:
		if uint64(n) > math.MaxUint32 {
			panic("msgpack string length exceeds uint32")
		}
		var hdr [5]byte
		hdr[0] = 0xDB
		binary.BigEndian.PutUint32(hdr[1:5], uint32(n))
		return append(hdr[:], text...)
	}
}

// Decode decodes one MsgPack value starting at pos with recursion depth limiting.
func Decode(data []byte, pos int) (any, int, error) {
	return decodeAt(data, pos, 0)
}

func decodeAt(data []byte, pos, depth int) (any, int, error) {
	if depth > maxMsgPackDepth {
		return nil, pos, errors.New("msgpack nesting depth exceeded")
	}
	total := len(data)
	if pos >= total {
		return nil, pos, errIncompleteMsgPack
	}
	tag := data[pos]
	pos++

	switch {
	case tag <= 0x7F:
		return int64(tag), pos, nil
	case tag >= 0xE0:
		return int64(int8(tag)), pos, nil
	case tag == 0xC0:
		return nil, pos, nil
	case tag == 0xC1:
		return nil, pos, errors.New("invalid msgpack tag 0xc1")
	case tag == 0xC2:
		return false, pos, nil
	case tag == 0xC3:
		return true, pos, nil
	case tag >= 0x90 && tag <= 0x9F:
		return decodeArray(data, pos, int(tag&0x0F), depth+1)
	case tag >= 0x80 && tag <= 0x8F:
		return decodeMap(data, pos, int(tag&0x0F), depth+1)
	case tag >= 0xA0 && tag <= 0xBF:
		n := int(tag & 0x1F)
		if pos+n > total {
			return nil, pos, errIncompleteMsgPack
		}
		return string(data[pos : pos+n]), pos + n, nil
	case tag == 0xD9 || tag == 0xC4:
		if pos+1 > total {
			return nil, pos, errIncompleteMsgPack
		}
		n := int(data[pos])
		pos++
		if pos+n > total {
			return nil, pos, errIncompleteMsgPack
		}
		raw := append([]byte(nil), data[pos:pos+n]...)
		if tag == 0xD9 {
			return string(raw), pos + n, nil
		}
		return raw, pos + n, nil
	case tag == 0xDA || tag == 0xC5:
		if pos+2 > total {
			return nil, pos, errIncompleteMsgPack
		}
		n := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		pos += 2
		if pos+n > total {
			return nil, pos, errIncompleteMsgPack
		}
		raw := append([]byte(nil), data[pos:pos+n]...)
		if tag == 0xDA {
			return string(raw), pos + n, nil
		}
		return raw, pos + n, nil
	case tag == 0xDB || tag == 0xC6:
		if pos+4 > total {
			return nil, pos, errIncompleteMsgPack
		}
		n := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		pos += 4
		if n < 0 || pos+n > total {
			return nil, pos, errIncompleteMsgPack
		}
		raw := append([]byte(nil), data[pos:pos+n]...)
		if tag == 0xDB {
			return string(raw), pos + n, nil
		}
		return raw, pos + n, nil
	case tag == 0xCC:
		if pos+1 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return uint64(data[pos]), pos + 1, nil
	case tag == 0xD0:
		if pos+1 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return int64(int8(data[pos])), pos + 1, nil
	case tag == 0xCD:
		if pos+2 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return uint64(binary.BigEndian.Uint16(data[pos : pos+2])), pos + 2, nil
	case tag == 0xD1:
		if pos+2 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return int64(int16(binary.BigEndian.Uint16(data[pos : pos+2]))), pos + 2, nil
	case tag == 0xCE:
		if pos+4 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return uint64(binary.BigEndian.Uint32(data[pos : pos+4])), pos + 4, nil
	case tag == 0xD2:
		if pos+4 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return int64(int32(binary.BigEndian.Uint32(data[pos : pos+4]))), pos + 4, nil
	case tag == 0xCA:
		if pos+4 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return float64(math.Float32frombits(binary.BigEndian.Uint32(data[pos : pos+4]))), pos + 4, nil
	case tag == 0xCF:
		if pos+8 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return binary.BigEndian.Uint64(data[pos : pos+8]), pos + 8, nil
	case tag == 0xD3:
		if pos+8 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return int64(binary.BigEndian.Uint64(data[pos : pos+8])), pos + 8, nil
	case tag == 0xCB:
		if pos+8 > total {
			return nil, pos, errIncompleteMsgPack
		}
		return math.Float64frombits(binary.BigEndian.Uint64(data[pos : pos+8])), pos + 8, nil
	case tag == 0xDC:
		if pos+2 > total {
			return nil, pos, errIncompleteMsgPack
		}
		cnt := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		return decodeArray(data, pos+2, cnt, depth+1)
	case tag == 0xDD:
		if pos+4 > total {
			return nil, pos, errIncompleteMsgPack
		}
		cnt := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		return decodeArray(data, pos+4, cnt, depth+1)
	case tag == 0xDE:
		if pos+2 > total {
			return nil, pos, errIncompleteMsgPack
		}
		cnt := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		return decodeMap(data, pos+2, cnt, depth+1)
	case tag == 0xDF:
		if pos+4 > total {
			return nil, pos, errIncompleteMsgPack
		}
		cnt := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		return decodeMap(data, pos+4, cnt, depth+1)
	case tag >= 0xD4 && tag <= 0xD8:
		extLen := 1 << (tag - 0xD4)
		if pos+1+extLen > total {
			return nil, pos, errIncompleteMsgPack
		}
		return nil, pos + 1 + extLen, nil
	case tag == 0xC7 || tag == 0xC8 || tag == 0xC9:
		hdrW := 1
		if tag == 0xC8 {
			hdrW = 2
		} else if tag == 0xC9 {
			hdrW = 4
		}
		if pos+hdrW > total {
			return nil, pos, errIncompleteMsgPack
		}
		var extLen int
		switch hdrW {
		case 1:
			extLen = int(data[pos])
		case 2:
			extLen = int(binary.BigEndian.Uint16(data[pos : pos+2]))
		case 4:
			extLen = int(binary.BigEndian.Uint32(data[pos : pos+4]))
		}
		pos += hdrW
		if extLen < 0 || extLen > total-pos-1 {
			return nil, pos, errIncompleteMsgPack
		}
		return nil, pos + 1 + extLen, nil
	default:
		return nil, pos, fmt.Errorf("unsupported msgpack tag 0x%x", tag)
	}
}

func decodeArray(data []byte, pos, cnt, depth int) ([]any, int, error) {
	if cnt < 0 || cnt > len(data)-pos {
		return nil, pos, errIncompleteMsgPack
	}
	arr := make([]any, 0, cnt)
	for i := 0; i < cnt; i++ {
		var item any
		var err error
		item, pos, err = decodeAt(data, pos, depth)
		if err != nil {
			return nil, pos, err
		}
		arr = append(arr, item)
	}
	return arr, pos, nil
}

func decodeMap(data []byte, pos, cnt, depth int) (map[string]any, int, error) {
	if cnt < 0 || cnt > (len(data)-pos)/2 {
		return nil, pos, errIncompleteMsgPack
	}
	m := make(map[string]any, cnt)
	for i := 0; i < cnt; i++ {
		var k, v any
		var err error
		k, pos, err = decodeAt(data, pos, depth)
		if err != nil {
			return nil, pos, err
		}
		v, pos, err = decodeAt(data, pos, depth)
		if err != nil {
			return nil, pos, err
		}
		m[fmt.Sprint(k)] = v
	}
	return m, pos, nil
}

// FormatEvalResult formats a decoded Neovim MsgPack value into a trimmed string.
func FormatEvalResult(val any) string {
	switch v := val.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case []byte:
		return strings.TrimSpace(string(v))
	case bool:
		if v {
			return "1"
		}
		return "0"
	case int64:
		return strconv.FormatInt(v, 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any, map[string]any:
		raw, err := json.Marshal(v)
		if err == nil {
			return string(raw)
		}
		return fmt.Sprint(v)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func encodeArrayHeader(n int) []byte {
	if n < 0 || uint64(n) > math.MaxUint32 {
		panic("msgpack array length out of uint32 range")
	}
	if n <= 15 {
		return []byte{byte(0x90 | n)}
	}
	if n <= 0xFFFF {
		var hdr [3]byte
		hdr[0] = 0xDC
		binary.BigEndian.PutUint16(hdr[1:], uint16(n))
		return hdr[:]
	}
	var hdr [5]byte
	hdr[0] = 0xDD
	binary.BigEndian.PutUint32(hdr[1:], uint32(n))
	return hdr[:]
}

func encodeValue(buf *bytes.Buffer, v any) {
	switch val := v.(type) {
	case nil:
		buf.WriteByte(0xC0)
	case bool:
		if val {
			buf.WriteByte(0xC3)
		} else {
			buf.WriteByte(0xC2)
		}
	case int:
		encodeInt64(buf, int64(val))
	case int64:
		encodeInt64(buf, val)
	case uint64:
		if val <= math.MaxInt64 {
			encodeInt64(buf, int64(val))
		} else {
			var b [9]byte
			b[0] = 0xCF
			binary.BigEndian.PutUint64(b[1:], val)
			buf.Write(b[:])
		}
	case string:
		buf.Write(EncodeStr(val))
	case []string:
		buf.Write(encodeArrayHeader(len(val)))
		for _, item := range val {
			buf.Write(EncodeStr(item))
		}
	case []any:
		buf.Write(encodeArrayHeader(len(val)))
		for _, item := range val {
			encodeValue(buf, item)
		}
	default:
		buf.Write(EncodeStr(fmt.Sprint(val)))
	}
}

func encodeInt64(buf *bytes.Buffer, n int64) {
	switch {
	case n >= 0 && n <= 0x7F:
		buf.WriteByte(byte(n))
	case n >= -32 && n < 0:
		buf.WriteByte(byte(n))
	case n >= math.MinInt8 && n <= math.MaxInt8:
		buf.Write([]byte{0xD0, byte(int8(n))})
	case n >= math.MinInt16 && n <= math.MaxInt16:
		var b [3]byte
		b[0] = 0xD1
		binary.BigEndian.PutUint16(b[1:], uint16(int16(n)))
		buf.Write(b[:])
	case n >= math.MinInt32 && n <= math.MaxInt32:
		var b [5]byte
		b[0] = 0xD2
		binary.BigEndian.PutUint32(b[1:], uint32(int32(n)))
		buf.Write(b[:])
	default:
		var b [9]byte
		b[0] = 0xD3
		binary.BigEndian.PutUint64(b[1:], uint64(n))
		buf.Write(b[:])
	}
}

// Call invokes method(params...) directly over an AF_UNIX Neovim MsgPack-RPC socket.
func Call(sock, method string, params []string, timeout time.Duration) (Status, any) {
	anyParams := make([]any, len(params))
	for i, p := range params {
		anyParams[i] = p
	}
	return CallAny(sock, method, anyParams, timeout)
}

// CallAny invokes method(params...) with structured MsgPack arguments over AF_UNIX.
func CallAny(sock, method string, params []any, timeout time.Duration) (Status, any) {
	if sock == "" || !envpath.IsOwnedSocketPath(sock) {
		return StatusConnErr, nil
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	var req bytes.Buffer
	req.Write([]byte{0x94, 0x00, 0x01}) // [0 (request), 1 (msgid), method, params]
	req.Write(EncodeStr(method))
	encodeValue(&req, params)

	conn, err := net.DialTimeout("unix", sock, timeout)
	if err != nil {
		return StatusConnErr, nil
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	if _, err := conn.Write(req.Bytes()); err != nil {
		return StatusConnErr, nil
	}

	var buf []byte
	chunk := make([]byte, 8192)
	for {
		n, err := conn.Read(chunk)
		if n > 0 {
			if len(buf)+n > maxMsgPackBufSize {
				return StatusConnErr, nil
			}
			buf = append(buf, chunk[:n]...)
			pos := 0
			for pos < len(buf) {
				msg, nextPos, decErr := Decode(buf, pos)
				if errors.Is(decErr, errIncompleteMsgPack) {
					break
				}
				if decErr != nil {
					return StatusConnErr, nil
				}
				pos = nextPos
				if arr, ok := msg.([]any); ok && len(arr) == 4 {
					if msgType, ok1 := asInt64(arr[0]); ok1 && msgType == 1 {
						if msgID, ok2 := asInt64(arr[1]); ok2 && msgID == 1 {
							if arr[2] != nil {
								return StatusRPCErr, arr[2]
							}
							return StatusOK, arr[3]
						}
					}
				}
			}
			if pos > 0 && pos <= len(buf) {
				rem := copy(buf, buf[pos:])
				buf = buf[:rem]
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) && method == "nvim_input" && len(buf) == 0 {
				return StatusOK, int64(0)
			}
			return StatusConnErr, nil
		}
	}
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case uint64:
		return int64(n), true
	default:
		return 0, false
	}
}

// RemoteExpr evaluates a Vimscript expression on sock via nvim_eval.
func RemoteExpr(sock, expr string, timeout time.Duration) (string, bool) {
	st, val := Call(sock, "nvim_eval", []string{expr}, timeout)
	if st != StatusOK {
		return "", false
	}
	return FormatEvalResult(val), true
}

// RemoteSend sends keys to sock via nvim_input.
func RemoteSend(sock, keys string, timeout time.Duration) bool {
	st, _ := Call(sock, "nvim_input", []string{keys}, timeout)
	return st == StatusOK
}

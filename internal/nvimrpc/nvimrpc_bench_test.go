package nvimrpc

import "testing"

func BenchmarkEncodeDecodeRoundTrip(b *testing.B) {
	const method = "nvim_exec_lua"
	const payload = `return vim.fn.getcwd() .. "\t" .. vim.api.nvim_buf_get_name(0)`
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var frame []byte
		frame = append(frame, 0x94, 0x00, 0x01)
		frame = append(frame, EncodeStr(method)...)
		frame = append(frame, 0x91)
		frame = append(frame, EncodeStr(payload)...)

		val, next, err := Decode(frame, 0)
		if err != nil || next != len(frame) || val == nil {
			b.Fatalf("decode failed: err=%v next=%d/%d", err, next, len(frame))
		}
	}
}

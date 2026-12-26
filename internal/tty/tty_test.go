package tty

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIsCharTTYAndRestoreNil(t *testing.T) {
	if IsCharTTY(nil) {
		t.Fatal("IsCharTTY(nil) = true, want false")
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "plain.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if IsCharTTY(f) {
		t.Fatal("IsCharTTY(regular file) = true, want false")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()
	if IsCharTTY(r) {
		t.Fatal("IsCharTTY(pipe) = true, want false")
	}
	if err := Restore(0, nil); err != nil {
		t.Fatalf("Restore(0, nil) = %v", err)
	}
}

func TestWaitReadablePipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()
	if WaitReadable(int(r.Fd()), 10*time.Millisecond) {
		t.Fatal("WaitReadable on empty pipe returned true")
	}
	if _, err := w.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if !WaitReadable(int(r.Fd()), 50*time.Millisecond) {
		t.Fatal("WaitReadable on ready pipe returned false")
	}
}

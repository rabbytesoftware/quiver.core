//go:build darwin || linux

package process

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

type wordPipe struct {
	path string
}

func newWordPipe(
	t *testing.T,
) wordPipe {
	t.Helper()
	path := filepath.Join(t.TempDir(), "said")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("Mkfifo() error = %v", err)
	}
	return wordPipe{path: path}
}

func (p wordPipe) next(
	t *testing.T,
	program Process,
) string {
	t.Helper()
	opened := make(chan *os.File, 1)
	go func() {
		reading, _ := os.Open(p.path)
		opened <- reading
	}()

	var reading *os.File
	select {
	case reading = <-opened:
	case <-program.Done():
		both := p.openBothEnds(t)
		reading = <-opened
		_ = both.Close()
	}
	defer func() { _ = reading.Close() }()
	word, err := io.ReadAll(reading)
	if err != nil || len(word) == 0 {
		t.Fatalf("the program ended without its word, error = %v", err)
	}
	return string(word)
}

func (p wordPipe) say(
	t *testing.T,
	word string,
) {
	t.Helper()
	both := p.openBothEnds(t)
	t.Cleanup(func() { _ = both.Close() })
	if _, err := both.WriteString(word); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
}

func (p wordPipe) openBothEnds(
	t *testing.T,
) *os.File {
	t.Helper()
	both, err := os.OpenFile(p.path, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("OpenFile() error = %v", err)
	}
	return both
}

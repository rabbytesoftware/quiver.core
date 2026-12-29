//go:build darwin || linux

package process

import (
	"bufio"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

type wordPipe struct {
	path string
	pipe *os.File
}

func newWordPipe(
	t *testing.T,
) wordPipe {
	t.Helper()
	path := filepath.Join(t.TempDir(), "said")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("Mkfifo() error = %v", err)
	}
	pipe, err := os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatalf("OpenFile() error = %v", err)
	}
	t.Cleanup(func() { _ = pipe.Close() })
	return wordPipe{path: path, pipe: pipe}
}

func (p wordPipe) next(
	t *testing.T,
) string {
	t.Helper()
	if err := p.pipe.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline() error = %v", err)
	}
	line, err := bufio.NewReader(p.pipe).ReadString('\n')
	if err != nil {
		t.Fatalf("the shell said nothing: %v", err)
	}
	return line
}

func (p wordPipe) say(
	t *testing.T,
	word string,
) {
	t.Helper()
	if _, err := p.pipe.WriteString(word); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
}

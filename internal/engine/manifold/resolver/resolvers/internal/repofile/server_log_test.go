package repofile_test

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"testing"
)

const lastWords = 512

type serverLog struct {
	mu    sync.Mutex
	lines []string
}

func newServerLog(
	t *testing.T,
) *serverLog {
	t.Helper()
	log := &serverLog{}
	t.Cleanup(func() { log.tellIfFailed(t) })
	return log
}

func (l *serverLog) uploadPack(
	w io.Writer,
	wanted io.Reader,
	serving *exec.Cmd,
) {
	var sent, said bytes.Buffer
	serving.Stdin = wanted
	serving.Stdout = io.MultiWriter(&sent, w)
	serving.Stderr = &said
	err := serving.Run()
	if err == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	last := sent.Bytes()[max(0, sent.Len()-lastWords):]
	l.lines = append(l.lines, fmt.Sprintf("%v: %v\nit said: %s\nit sent last: %q", serving.Args, err, &said, last))
}

func (l *serverLog) tellIfFailed(
	t *testing.T,
) {
	t.Helper()
	if !t.Failed() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.lines {
		t.Error(line)
	}
}

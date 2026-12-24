//go:build linux

package proclist

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const bootLine = "\nbtime "

func BeganAt(
	entry Entry,
) (time.Time, error) {
	raw, err := os.ReadFile(filepath.Join(procFolder, "stat"))
	if err != nil {
		return time.Time{}, fmt.Errorf("proclist: when the machine started: %w", err)
	}
	_, after, _ := bytes.Cut(raw, []byte(bootLine))
	line, _, _ := bytes.Cut(after, []byte("\n"))
	booted, err := strconv.ParseInt(string(line), 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("proclist: when the machine started: %w", err)
	}
	return time.Unix(booted, entry.StartedAt.UnixNano()), nil
}

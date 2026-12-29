package process

import (
	"os"
	"path/filepath"
	"testing"
)

func newOutput(
	t *testing.T,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "output.log")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}

func (p *baseProcess) outputPath() string {
	return p.config.OutputPath
}

func printedBy(
	t *testing.T,
	proc Process,
) string {
	t.Helper()
	printed, err := os.ReadFile(proc.(interface{ outputPath() string }).outputPath())
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	return string(printed)
}

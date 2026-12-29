package hold

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
)

func Start(
	ctx context.Context,
	cmd *exec.Cmd,
	outputPath string,
) (awaitReleased func(), err error) {
	if outputPath == "" {
		return func() {}, cmd.Start()
	}
	output, err := open(outputPath)
	if err != nil {
		slog.WarnContext(ctx, "runtime: what the program prints is thrown away", "err", err)
		return func() {}, cmd.Start()
	}
	defer func() { _ = output.Close() }()

	cmd.Stdout, cmd.Stderr = output, output
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() { awaitFree(outputPath) }, nil
}

func open(
	path string,
) (*os.File, error) {
	output, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return nil, fmt.Errorf("open output: %w", err)
	}
	if err := mark(output); err != nil {
		return nil, fmt.Errorf("hold output: %w", errors.Join(err, output.Close()))
	}
	return output, nil
}

package hold

import (
	"context"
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
	outputPath = filepath.Clean(outputPath)
	output, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		slog.WarnContext(ctx, "runtime: what the program prints is thrown away", "err", err)
		return func() {}, cmd.Start()
	}
	defer func() { _ = output.Close() }()

	awaitReleased, forget, err := watch(output, outputPath)
	if err != nil {
		slog.WarnContext(ctx, "runtime: nobody can tell who holds the output, the step ends with its shell", "err", err)
		awaitReleased, forget = func() {}, func() {}
	}
	cmd.Stdout, cmd.Stderr = output, output
	if err := cmd.Start(); err != nil {
		forget()
		return nil, fmt.Errorf("start program: %w", err)
	}
	return awaitReleased, nil
}

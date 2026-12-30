package footprint

import (
	"context"
	"fmt"
)

type MovedOut func(
	ctx context.Context,
	workDir string,
) ([]string, error)

func Total(
	ctx context.Context,
	workDir string,
	movedOut []MovedOut,
) (bytes int64, files int, err error) {
	folders := []string{workDir}
	for _, ask := range movedOut {
		moved, err := ask(ctx, workDir)
		if err != nil {
			return 0, 0, fmt.Errorf("moved out of %s: %w", workDir, err)
		}
		folders = append(folders, moved...)
	}
	for _, folder := range folders {
		size, count, err := Count(ctx, folder)
		if err != nil {
			return 0, 0, err
		}
		bytes += size
		files += count
	}
	return bytes, files, nil
}

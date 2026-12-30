package vault

import "context"

type MovedOut func(
	ctx context.Context,
	workDir string,
) ([]string, error)

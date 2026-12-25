package repofile

import "errors"

var (
	ErrTooLarge     = errors.New("repofile: the repository is too large to fetch")
	ErrFileTooLarge = errors.New("repofile: the file is too large")
	ErrNoFile       = errors.New("repofile: no such file")
	ErrNoRef        = errors.New("repofile: no such tag, branch or commit")
)

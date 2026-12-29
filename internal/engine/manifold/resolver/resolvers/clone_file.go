package resolvers

import (
	"fmt"

	"github.com/go-git/go-billy/v5"
)

type cloneFile struct {
	billy.File
	folder *cloneFolder
}

func (f *cloneFile) Write(
	content []byte,
) (int, error) {
	if f.folder.left.Add(-int64(len(content))) < 0 {
		return 0, fmt.Errorf("resolver: write the clone: %w", ErrRepositoryTooLarge)
	}
	return f.File.Write(content)
}

func (f *cloneFile) Read(
	into []byte,
) (int, error) {
	if err := f.folder.ended(); err != nil {
		return 0, fmt.Errorf("resolver: read the clone: %w", err)
	}
	return f.File.Read(into)
}

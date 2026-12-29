package resolvers

import (
	"io"

	"github.com/go-git/go-git/v5/storage/filesystem"
)

type cloneStorage struct {
	*filesystem.Storage
	folder *cloneFolder
	limit  uint64
}

func (s *cloneStorage) PackfileWriter() (io.WriteCloser, error) {
	file, err := s.folder.TempFile("", "incoming-")
	if err != nil {
		return nil, err
	}
	return &incomingPack{File: file, clone: s}, nil
}

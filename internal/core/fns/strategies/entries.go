package strategies

import (
	stderrors "errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/errors"
)

var ErrNotAFolder = stderrors.New("not a folder")

func Entries(
	path string,
) ([]fs.DirEntry, error) {
	folder := filepath.Clean(path)
	entries, err := os.ReadDir(folder)
	return entries, errors.Op("Entries", folder, confirmed(folder, err))
}

func confirmed(
	folder string,
	err error,
) error {
	if !stderrors.Is(err, fs.ErrNotExist) {
		return err
	}
	info, statErr := os.Stat(folder)
	if statErr != nil || info.IsDir() {
		return err
	}
	return ErrNotAFolder
}

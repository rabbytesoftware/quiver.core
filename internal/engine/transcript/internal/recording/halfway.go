package recording

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/filename"
)

func IsHalfMoved(
	run string,
	one string,
	other string,
) bool {
	current := filename.Filename(run) + currentSuffix
	return isSameFile(filepath.Join(one, current), filepath.Join(other, current))
}

func FilesIn(
	folder string,
	run string,
) (count int) {
	for _, suffix := range []string{currentSuffix, olderSuffix, labelSuffix} {
		if _, err := os.Stat(filepath.Join(folder, filename.Filename(run)+suffix)); err != nil {
			continue
		}
		count++
	}
	return count
}

func isSameFile(
	one string,
	other string,
) bool {
	first, err := os.Stat(one)
	if err != nil {
		return false
	}
	second, err := os.Stat(other)
	return err == nil && os.SameFile(first, second)
}

func (r *recording) linkOnce(
	from string,
	to string,
) error {
	err := r.link(from, to)
	if errors.Is(err, fs.ErrExist) && isSameFile(from, to) {
		return nil
	}
	return err
}

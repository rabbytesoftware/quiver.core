package download

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

const (
	stagingMarker = ".fetch-"
	asideMarker   = ".replaced-"
	suffixBytes   = 8
)

type renameFn func(oldPath, newPath string) error

// ErrDestinationIsDirectory means a fetch step's "to" names a directory,
// which a download never replaces.
var ErrDestinationIsDirectory = errors.New("download: destination is a directory")

func stagingPath(
	dst string,
) (string, error) {
	if err := refuseDirectory(dst); err != nil {
		return "", err
	}
	dir, base := filepath.Split(dst)
	return filepath.Join(dir, "."+base+stagingMarker+randomSuffix()), nil
}

func refuseDirectory(
	dst string,
) error {
	info, err := os.Stat(dst)
	if err == nil && info.IsDir() {
		return fmt.Errorf("download: %s: %w", dst, ErrDestinationIsDirectory)
	}
	return nil
}

func replaceFile(
	staged string,
	dst string,
	rename renameFn,
) error {
	if err := rename(staged, dst); err == nil {
		return nil
	}
	if err := refuseDirectory(dst); err != nil {
		return err
	}
	if err := workfs.Swap(staged, dst, workfs.AsideOf(dst), rename); err != nil {
		return fmt.Errorf("download: replace %s: %w", dst, err)
	}
	return nil
}

// keepMode gives the staged download the mode of the file it replaces, as
// writing into that file did: an executable fetched again stays executable.
func keepMode(
	staged string,
	dst string,
) {
	info, err := os.Stat(dst)
	if err != nil {
		return
	}
	_ = os.Chmod(staged, info.Mode().Perm())
}

// staleAge is how old a leftover must be before a fetch removes it: longer
// than any download runs, so a concurrent fetch of the same destination never
// loses the staging file it is still writing.
const staleAge = 24 * time.Hour

func sweepStale(
	dst string,
) {
	workfs.SweepAsides(filepath.Dir(dst), os.ReadDir, os.Remove)
	sweepStaleWith(dst, os.Remove)
}

// sweepStaleWith clears a leftover's read-only bit before removing it: an
// aside file keeps the mode of the destination it was, and Windows refuses
// to remove a read-only file. A symlink leftover is removed as a link, and
// its target's mode is never touched.
func sweepStaleWith(
	dst string,
	remove func(path string) error,
) {
	dir, base := filepath.Split(dst)
	entries, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-staleAge)
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "."+base+stagingMarker) && !strings.HasPrefix(name, base+asideMarker) {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			path := filepath.Join(dir, name)
			if info.Mode()&os.ModeSymlink == 0 {
				_ = os.Chmod(path, info.Mode().Perm()|0o200)
			}
			_ = remove(path)
		}
	}
}

// randomSuffix never fails: crypto/rand.Read aborts the process rather than
// return an error.
func randomSuffix() string {
	b := make([]byte, suffixBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

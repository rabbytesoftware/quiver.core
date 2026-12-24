package folderrecord

import (
	"os"
	"path/filepath"
	"time"
)

const (
	attempts = 40
	pause    = 25 * time.Millisecond
)

func readFile(
	path string,
) (data []byte, err error) {
	err = whileInUse(isInUse, pause, func() error {
		data, err = os.ReadFile(filepath.Clean(path))
		return err
	})
	return data, err
}

func whileInUse(
	isInUse func(err error) bool,
	pause time.Duration,
	attempt func() error,
) error {
	for range attempts - 1 {
		err := attempt()
		if err == nil || !isInUse(err) {
			return err
		}
		time.Sleep(pause)
	}
	return attempt()
}

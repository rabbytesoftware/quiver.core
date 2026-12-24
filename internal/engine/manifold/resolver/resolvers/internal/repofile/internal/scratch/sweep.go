package scratch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
)

func Sweep(
	parent string,
) error {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return fmt.Errorf("scratch: sweep: %w", err)
	}
	var errs []error
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		errs = append(errs, removeLeft(filepath.Join(parent, entry.Name())))
	}
	return errors.Join(errs...)
}

func removeLeft(
	folder string,
) error {
	claim, err := filelock.TryHold(folder + claimSuffix)
	if errors.Is(err, filelock.ErrHeld) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("scratch: sweep: %w", err)
	}
	if err := errors.Join(os.RemoveAll(folder), letGo(folder, claim)); err != nil {
		return fmt.Errorf("scratch: sweep: %w", err)
	}
	return nil
}

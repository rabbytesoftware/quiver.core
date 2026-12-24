package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
)

const partialSuffix = ".part"

type heldFile struct {
	folder   string
	owner    string
	url      string
	checksum string
}

func (f heldFile) path() string {
	name := sha256.Sum256([]byte(f.url + "\n" + f.checksum))
	return filepath.Join(f.folder, hex.EncodeToString(name[:]))
}

func (f heldFile) partial() string {
	return f.path() + partialSuffix
}

func (f heldFile) received() (int64, *int64) {
	size, whole := f.whole()
	if whole {
		return size, &size
	}
	info, err := os.Stat(f.partial())
	if err != nil {
		return 0, nil
	}
	return info.Size(), nil
}

func (f heldFile) whole() (int64, bool) {
	info, err := os.Stat(f.path())
	if err != nil {
		return 0, false
	}
	kept, err := sealAt(f.path())
	if err != nil || !kept.fits(f.owner, info) {
		return 0, false
	}
	return info.Size(), true
}

func (f heldFile) isThere() bool {
	_, err := os.Stat(f.path())
	return err == nil
}

func (f heldFile) keep(
	destinations []string,
) error {
	if err := f.sealAs(f.partial(), destinations); err != nil {
		return err
	}
	if err := os.Rename(f.partial(), f.path()); err != nil {
		return fmt.Errorf("download: keep: %w", err)
	}
	if err := fns.DiscardPartial(f.partial()); err != nil {
		return fmt.Errorf("download: keep: %w", err)
	}
	return nil
}

func (f heldFile) promise(
	destinations []string,
) error {
	kept, err := sealAt(f.path())
	if err != nil {
		return fmt.Errorf("download: promise a held file: %w", err)
	}
	promised := slices.Clone(kept.Destinations)
	for _, destination := range destinations {
		if slices.Contains(promised, destination) {
			continue
		}
		promised = append(promised, destination)
	}
	if len(promised) == len(kept.Destinations) {
		return nil
	}
	kept.Destinations = promised
	return kept.writeFor(f.path())
}

func (f heldFile) sealAs(
	written string,
	destinations []string,
) error {
	info, err := os.Stat(written)
	if err != nil {
		return fmt.Errorf("download: keep: %w", err)
	}
	return newSeal(f.owner, info, destinations).writeFor(f.path())
}

func (f heldFile) forget() error {
	return errors.Join(removed(f.path()), removed(f.path()+sealSuffix))
}

func (f heldFile) takeTo(
	ctx context.Context,
	staged string,
	destination string,
) error {
	kept, err := sealAt(f.path())
	if err != nil {
		return fmt.Errorf("download: take the held file: %w", err)
	}
	rest := slices.DeleteFunc(slices.Clone(kept.Destinations), func(other string) bool { return other == destination })
	isLast := len(rest) == 0 && len(kept.Destinations) > 0
	if isLast && os.Rename(f.path(), staged) == nil {
		return f.forget()
	}
	if err := duplicate(ctx, f.path(), staged); err != nil {
		return fmt.Errorf("download: take the held file: %w", err)
	}
	if isLast {
		return f.forget()
	}
	kept.Destinations = rest
	return kept.writeFor(f.path())
}

func removed(
	path string,
) error {
	err := os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

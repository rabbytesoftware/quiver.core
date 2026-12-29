package trim

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/part"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/redact"
)

func TailFrom(
	path string,
	freed int64,
	limit int64,
	tail int64,
	secrets []string,
) (int64, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return freed, fmt.Errorf("trim: %w", err)
	}
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil || size-freed <= limit {
		return freed, errors.Join(err, file.Close())
	}
	pieces := redact.Pieces(secrets)
	margin := min(redact.Margin(pieces), size-tail-freed)
	last, err := io.ReadAll(io.NewSectionReader(file, size-tail-margin, tail+margin))
	if err := errors.Join(err, file.Close()); err != nil {
		return freed, fmt.Errorf("trim: %w", err)
	}
	return size - int64(len(part.FromLineStart(last[redact.Past(last, int(margin), pieces):]))), nil
}

func ToNothing(
	path string,
	limit int64,
) error {
	info, err := os.Stat(path)
	if err != nil || info.Size() <= limit {
		return err
	}
	return DropBefore(path, info.Size())
}

func DropBefore(
	path string,
	from int64,
) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("trim: %w", err)
	}
	if err := errors.Join(dropBefore(file, from), file.Close()); err != nil {
		return fmt.Errorf("trim: %w", err)
	}
	return nil
}

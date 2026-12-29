package trim

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/redact"
)

func ToTail(
	path string,
	freed int64,
	limit int64,
	tail int64,
	secrets []string,
) (removed, nowFreed int64, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, freed, fmt.Errorf("trim: %w", err)
	}
	if info.Size()-freed <= limit {
		return 0, freed, nil
	}

	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return 0, freed, fmt.Errorf("trim: %w", err)
	}
	pieces := redact.Pieces(secrets)
	margin := min(redact.Margin(pieces), info.Size()-tail-freed)
	last, err := io.ReadAll(io.NewSectionReader(file, info.Size()-tail-margin, tail+margin))
	if err != nil {
		return 0, freed, fmt.Errorf("trim: %w", errors.Join(err, file.Close()))
	}
	lines := fromLineStart(last[redact.Past(last, int(margin), pieces):])
	from := info.Size() - int64(len(lines))
	removed, nowFreed, err = dropBefore(file, freed, from, lines)
	if err := errors.Join(err, file.Close()); err != nil {
		return removed, nowFreed, fmt.Errorf("trim: %w", err)
	}
	return removed, nowFreed, nil
}

func fromLineStart(
	last []byte,
) []byte {
	_, lines, _ := bytes.Cut(last, []byte("\n"))
	if len(lines) == 0 {
		return last
	}
	return lines
}

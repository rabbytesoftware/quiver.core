package strategies

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	markSuffix     = ".mark"
	partialMode    = 0o600
	weakMarkPrefix = "W/"
)

type partial struct {
	path string
	size int64
	mark string
}

func partialAt(
	path string,
) partial {
	info, err := os.Stat(path)
	if err != nil {
		return partial{path: path}
	}
	mark, err := os.ReadFile(filepath.Clean(path + markSuffix))
	if err != nil || len(mark) == 0 {
		return partial{path: path}
	}
	return partial{path: path, size: info.Size(), mark: string(mark)}
}

func DiscardPartial(
	path string,
) error {
	return errors.Join(removeIfThere(path), removeIfThere(path+markSuffix))
}

func removeIfThere(
	path string,
) error {
	err := os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (p partial) open(
	offset int64,
	mark string,
) (*os.File, error) {
	if offset > 0 {
		return os.OpenFile(p.path, os.O_WRONLY|os.O_APPEND, partialMode)
	}
	return p.restart(mark)
}

func (p partial) restart(
	mark string,
) (*os.File, error) {
	if err := removeIfThere(p.path + markSuffix); err != nil {
		return nil, fmt.Errorf("forget the mark: %w", err)
	}
	file, err := os.Create(p.path)
	if err != nil {
		return nil, err
	}
	if mark == "" {
		return file, nil
	}
	if err := os.WriteFile(p.path+markSuffix, []byte(mark), partialMode); err != nil {
		return nil, errors.Join(fmt.Errorf("keep the mark: %w", err), file.Close())
	}
	return file, nil
}

func resumableMarkOf(
	header http.Header,
) string {
	if encodingOf(header) != "" {
		return ""
	}
	return markOf(header)
}

func markOf(
	header http.Header,
) string {
	etag := header.Get("ETag")
	if etag != "" && !strings.HasPrefix(etag, weakMarkPrefix) {
		return etag
	}
	return header.Get("Last-Modified")
}

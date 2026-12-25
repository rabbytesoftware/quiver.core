package recording

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

func noFile(
	err error,
) error {
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNoFile
	}
	return fmt.Errorf("recording: open: %w", err)
}

func ignoreMissing(
	err error,
) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrNoFile) {
		return nil
	}
	return err
}

func removeIfPresent(
	root *os.Root,
	name string,
) error {
	if err := ignoreMissing(root.Remove(name)); err != nil {
		return fmt.Errorf("recording: remove: %w", err)
	}
	return nil
}

func sizeOf(
	root *os.Root,
	name string,
) (int64, error) {
	info, err := root.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("recording: size: %w", err)
	}
	return info.Size(), nil
}

func empty(
	root *os.Root,
	name string,
) error {
	file, err := openToEmpty(root, name)
	if err != nil {
		return err
	}
	if err := errors.Join(file.Truncate(0), file.Close()); err != nil {
		return fmt.Errorf("recording: empty: %w", err)
	}
	return nil
}

func openToEmpty(
	root *os.Root,
	name string,
) (*os.File, error) {
	file, err := root.OpenFile(name, os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("recording: empty: %w", err)
	}
	return file, nil
}

func create(
	root *os.Root,
	name string,
) error {
	file, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("recording: create: %w", err)
	}
	return file.Close()
}

func appendTo(
	root *os.Root,
	to string,
	from string,
	offset int64,
	length int64,
) (end int64, err error) {
	src, err := root.Open(from)
	if err != nil {
		return offset, err
	}
	defer func() { _ = src.Close() }()

	dst, err := root.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return offset, err
	}
	written, err := io.Copy(dst, io.NewSectionReader(src, offset, length))
	return offset + written, errors.Join(err, dst.Close())
}

func copyFile(
	from string,
	to string,
) (err error) {
	src, err := os.Open(filepath.Clean(from))
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	dst, err := os.OpenFile(filepath.Clean(to), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dst.Close()) }()

	_, err = io.Copy(dst, src)
	return err
}

package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
)

func duplicate(
	ctx context.Context,
	from string,
	to string,
) error {
	if clone(from, to) == nil {
		return nil
	}
	return copyFile(ctx, from, to)
}

func copyFile(
	ctx context.Context,
	from string,
	to string,
) error {
	source, err := os.Open(filepath.Clean(from))
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	target, err := os.Create(filepath.Clean(to))
	if err != nil {
		return err
	}
	digest := sha256.New()
	err = copyUntilCancelled(ctx, io.MultiWriter(target, digest), source)
	if closeErr := target.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return verifyChecksum(ctx, to, hex.EncodeToString(digest.Sum(nil)), from)
}

package workfs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const secondAside = 2

type InUse func(
	ctx context.Context,
	folder string,
) bool

func Aside(
	place string,
) string {
	return place + AsideSuffix
}

func HiddenAside(
	place string,
) string {
	return filepath.Join(filepath.Dir(place), "."+filepath.Base(place)+AsideSuffix)
}

func BeforeAside(
	path string,
) string {
	elements := strings.Split(path, string(filepath.Separator))
	for i, element := range elements {
		name, _, isAside := strings.Cut(element, AsideSuffix)
		if !isAside {
			continue
		}
		elements[i] = strings.TrimPrefix(name, ".")
	}
	return strings.Join(elements, string(filepath.Separator))
}

func FreeAside(
	aside string,
) string {
	number := secondAside
	for isThere(aside + strconv.Itoa(number)) {
		number++
	}
	return aside + strconv.Itoa(number)
}

func Retire(
	ctx context.Context,
	aside string,
	isUsed InUse,
	rename func(
		from string,
		to string,
	) error,
) error {
	if err := clearAll(ctx, aside, isUsed); err != nil {
		return err
	}
	if !isThere(aside) {
		return nil
	}
	if err := rename(aside, FreeAside(aside)); err != nil {
		return fmt.Errorf("keep %s: %w", aside, Explained(err))
	}
	return nil
}

func allAsides(
	aside string,
) (asides []string, err error) {
	entries, err := os.ReadDir(filepath.Dir(aside))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("which ones are set aside: %w", err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), filepath.Base(aside)) {
			continue
		}
		asides = append(asides, filepath.Join(filepath.Dir(aside), entry.Name()))
	}
	return asides, nil
}

func Clear(
	ctx context.Context,
	asides []string,
	isUsed InUse,
) error {
	failures := []error{}
	for _, aside := range asides {
		failures = append(failures, clearOne(ctx, aside, isUsed))
	}
	return errors.Join(failures...)
}

func clearOne(
	ctx context.Context,
	aside string,
	isUsed InUse,
) error {
	if isUsed(ctx, aside) {
		slog.InfoContext(ctx, "wizard: a program that was replaced still runs, its files stay", "path", aside)
		return nil
	}
	if err := os.RemoveAll(aside); err != nil {
		return fmt.Errorf("remove %s: %w", aside, Explained(err))
	}
	return nil
}

func clearAll(
	ctx context.Context,
	aside string,
	isUsed InUse,
) error {
	asides, err := allAsides(aside)
	if err != nil {
		return err
	}
	return Clear(ctx, asides, isUsed)
}

func isThere(
	path string,
) bool {
	_, err := os.Lstat(path)
	return err == nil
}

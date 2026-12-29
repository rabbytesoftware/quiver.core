package output

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/trim"
)

const (
	folderName = "output"
	folderMode = 0o700
	fileMode   = 0o600
	limit      = 8 << 20
	tail       = 1 << 20
	lookEvery  = time.Second
)

type Output interface {
	Begin(
		ctx context.Context,
		ns domain.Namespace,
		method string,
	) string
	KeepInLimit(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		ended <-chan struct{},
	)
	Drop(
		ctx context.Context,
		ns domain.Namespace,
	)
}

type output struct {
	logs func() (string, error)
}

func New(
	logs func() (string, error),
) Output {
	return &output{logs: logs}
}

func (o *output) Begin(
	ctx context.Context,
	ns domain.Namespace,
	method string,
) string {
	path, err := o.begin(ns, method)
	if err != nil {
		slog.WarnContext(ctx, "wizard: no file for what a method prints", "ns", ns, "method", method, "err", err)
		return ""
	}
	return path
}

func (o *output) KeepInLimit(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	ended <-chan struct{},
) {
	path, err := o.pathOf(ns, method)
	if err != nil {
		return
	}
	looks := time.NewTicker(lookEvery)
	defer looks.Stop()

	for isTimeToLook(ended, looks.C) {
		err := trim.ToTail(path, limit, tail)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.WarnContext(ctx, "wizard: output over its limit", "ns", ns, "method", method, "err", err)
		}
	}
}

func (o *output) Drop(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := o.drop(ns); err != nil {
		slog.WarnContext(ctx, "wizard: output not removed", "ns", ns, "err", err)
	}
}

func (o *output) begin(
	ns domain.Namespace,
	method string,
) (string, error) {
	path, err := o.pathOf(ns, method)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), folderMode); err != nil {
		return "", fmt.Errorf("output folder: %w", err)
	}
	_ = os.Remove(path)
	if err := os.WriteFile(path, nil, fileMode); err != nil {
		return "", fmt.Errorf("empty output: %w", err)
	}
	return path, nil
}

func (o *output) drop(
	ns domain.Namespace,
) error {
	logs, err := o.logs()
	if err != nil {
		return err
	}
	folder := filepath.Join(logs, folderName)
	files, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("list output: %w", err)
	}
	var refused error
	for _, file := range files {
		if strings.HasPrefix(file.Name(), short(ns.String())+".") {
			refused = errors.Join(refused, os.Remove(filepath.Join(folder, file.Name())))
		}
	}
	return refused
}

func (o *output) pathOf(
	ns domain.Namespace,
	method string,
) (string, error) {
	logs, err := o.logs()
	if err != nil {
		return "", err
	}
	return filepath.Join(logs, folderName, short(ns.String())+"."+short(method)+".log"), nil
}

func short(
	name string,
) string {
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:6])
}

func isTimeToLook(
	ended <-chan struct{},
	looks <-chan time.Time,
) bool {
	select {
	case <-ended:
		return false
	case <-looks:
		return true
	}
}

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
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/part"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/redact"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/trim"
)

const (
	folderName = "output"
	folderMode = 0o700
	fileMode   = 0o600
	limit      = 8 << 20
	tail       = 1 << 20
	partSize   = 256 << 10
	lookEvery  = time.Second
	readEvery  = 250 * time.Millisecond
)

type Output interface {
	Begin(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		ended <-chan struct{},
	) string
	TakeUp(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		ended <-chan struct{},
	)
	Read(
		ctx context.Context,
		query models.OutputQuery,
	) (domainRuntime.Output, error)
	Drop(
		ctx context.Context,
		ns domain.Namespace,
	)
}

type output struct {
	logs func() (string, error)

	mu   sync.Mutex
	runs map[string]<-chan struct{}
}

func New(
	logs func() (string, error),
) Output {
	return &output{logs: logs, runs: make(map[string]<-chan struct{})}
}

func (o *output) Begin(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	ended <-chan struct{},
) string {
	path, err := o.begin(ns, method, ended)
	if err != nil {
		slog.WarnContext(ctx, "wizard: no file for what a method prints", "ns", ns, "method", method, "err", err)
		return ""
	}
	go keepInLimit(ctx, path, ended)
	return path
}

func (o *output) TakeUp(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	ended <-chan struct{},
) {
	path, err := o.pathOf(ns, method)
	if err != nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.runs[path] = ended
	go keepInLimit(ctx, path, ended)
}

func (o *output) Read(
	ctx context.Context,
	query models.OutputQuery,
) (domainRuntime.Output, error) {
	path, err := o.pathOf(query.Namespace, query.Method)
	if err != nil {
		return domainRuntime.Output{}, err
	}
	run := o.runOf(path)
	looks := time.NewTicker(readEvery)
	defer looks.Stop()

	for {
		output, err := o.readPart(path, run, query)
		isNews := output.Text != "" || output.Reset || !output.Running
		if err != nil || !query.Wait || isNews {
			return output, err
		}
		select {
		case <-ctx.Done():
			return domainRuntime.Output{}, ctx.Err()
		case <-run:
		case <-looks.C:
		}
	}
}

func (o *output) readPart(
	path string,
	run <-chan struct{},
	query models.OutputQuery,
) (domainRuntime.Output, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.runs[path] != run {
		return domainRuntime.Output{Reset: true, Running: true}, nil
	}
	isRunning := isOpen(run)
	piece, err := part.Read(path, query.Since, partSize, isRunning)
	if errors.Is(err, os.ErrNotExist) {
		return domainRuntime.Output{}, fmt.Errorf("%s of %s: %w", query.Method, query.Namespace, models.ErrNoOutput)
	}
	if err != nil {
		return domainRuntime.Output{}, err
	}
	return domainRuntime.Output{
		Text:    redact.Values(piece.Text, query.Secrets),
		Next:    piece.Next,
		Reset:   piece.Reset,
		Running: isRunning,
	}, nil
}

func (o *output) runOf(
	path string,
) <-chan struct{} {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.runs[path]
}

func isOpen(
	run <-chan struct{},
) bool {
	if run == nil {
		return false
	}
	select {
	case <-run:
		return false
	default:
		return true
	}
}

func keepInLimit(
	ctx context.Context,
	path string,
	ended <-chan struct{},
) {
	looks := time.NewTicker(lookEvery)
	defer looks.Stop()

	for isTimeToLook(ended, looks.C) {
		err := trim.ToTail(path, limit, tail)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.WarnContext(ctx, "wizard: output over its limit", "file", path, "err", err)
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
	ended <-chan struct{},
) (string, error) {
	path, err := o.pathOf(ns, method)
	if err != nil {
		return "", err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.runs[path] = ended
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

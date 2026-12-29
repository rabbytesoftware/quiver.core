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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/note"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/part"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/trim"
)

const (
	folderName = "output"
	noteSuffix = ".json"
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
		req models.RunRequest,
		ended <-chan struct{},
	) string
	TakeUp(
		ctx context.Context,
		req models.RunRequest,
		ended <-chan struct{},
	)
	Read(
		ctx context.Context,
		query models.OutputQuery,
	) (domainRuntime.Output, error)
	Move(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	)
	Drop(
		ctx context.Context,
		ns domain.Namespace,
	)
}

type output struct {
	logs func() (string, error)

	mu      sync.Mutex
	running map[string]<-chan struct{}
}

func New(
	logs func() (string, error),
) Output {
	return &output{logs: logs, running: make(map[string]<-chan struct{})}
}

func (o *output) Begin(
	ctx context.Context,
	req models.RunRequest,
	ended <-chan struct{},
) string {
	file, err := o.begin(req)
	if err != nil {
		slog.WarnContext(ctx, "wizard: what the method prints is thrown away", "ns", req.Namespace, "method", req.Method, "err", err)
		return ""
	}
	o.keep(ctx, req, file, ended)
	return file
}

func (o *output) TakeUp(
	ctx context.Context,
	req models.RunRequest,
	ended <-chan struct{},
) {
	_, known, err := o.newest(req.Namespace, req.Method)
	if err != nil {
		slog.WarnContext(ctx, "wizard: no output to take up", "ns", req.Namespace, "method", req.Method, "err", err)
		return
	}
	o.keep(ctx, req, known.File, ended)
}

func (o *output) Read(
	ctx context.Context,
	query models.OutputQuery,
) (domainRuntime.Output, error) {
	printed, err := o.read(query)
	for err == nil && query.Wait && !isNews(printed) {
		if !tick.Pause(ctx, readEvery) {
			return domainRuntime.Output{}, ctx.Err()
		}
		printed, err = o.read(query)
	}
	return printed, err
}

func (o *output) Move(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) {
	o.mu.Lock()
	defer o.mu.Unlock()
	folder, err := o.folder()
	if err == nil {
		err = o.moveAll(folder, short(from.String())+".", short(to.String())+".")
	}
	if err != nil {
		slog.WarnContext(ctx, "wizard: output not moved", "from", from, "to", to, "err", err)
	}
}

func (o *output) Drop(
	ctx context.Context,
	ns domain.Namespace,
) {
	o.mu.Lock()
	defer o.mu.Unlock()
	folder, err := o.folder()
	if err == nil {
		err = sweep(folder, short(ns.String())+".")
	}
	if err != nil {
		slog.WarnContext(ctx, "wizard: output not removed", "ns", ns, "err", err)
	}
}

func (o *output) begin(
	req models.RunRequest,
) (string, error) {
	folder, err := o.folder()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, folderMode); err != nil {
		return "", fmt.Errorf("output folder: %w", err)
	}

	o.mu.Lock()
	defer o.mu.Unlock()
	notePath := notePathIn(folder, req.Namespace, req.Method)
	file, start := following(notePath, 0)
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		return "", fmt.Errorf("new output: %w", err)
	}
	if err := note.Save(notePath, note.Note{File: file, Start: start, Secrets: req.Secrets}); err != nil {
		return "", errors.Join(err, os.Remove(file))
	}
	o.sweepUnnoted(folder)
	return file, nil
}

func (o *output) keep(
	ctx context.Context,
	req models.RunRequest,
	file string,
	ended <-chan struct{},
) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.running[file] = ended
	go o.keepInLimit(ctx, req, file, ended)
}

func (o *output) keepInLimit(
	ctx context.Context,
	req models.RunRequest,
	file string,
	ended <-chan struct{},
) {
	looks := time.NewTicker(lookEvery)
	defer looks.Stop()

	for isTimeToLook(ended, looks.C) {
		if err := o.trim(req, file); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.WarnContext(ctx, "wizard: output over its limit", "ns", req.Namespace, "method", req.Method, "err", err)
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.running, file)
}

func (o *output) trim(
	req models.RunRequest,
	file string,
) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	notePath, known, err := o.newest(req.Namespace, req.Method)
	if err != nil {
		return err
	}
	if known.File != file {
		return trim.ToNothing(file, limit)
	}
	from, err := trim.TailFrom(file, known.Freed, limit, tail, known.Secrets)
	if err != nil || from == known.Freed {
		return err
	}
	known.Start, known.Freed = known.Start+from-known.Freed, trim.FreedBy(from)
	if err := note.Save(notePath, known); err != nil {
		return err
	}
	return trim.DropBefore(file, from)
}

func (o *output) read(
	query models.OutputQuery,
) (domainRuntime.Output, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	_, known, err := o.newest(query.Namespace, query.Method)
	if errors.Is(err, os.ErrNotExist) {
		return domainRuntime.Output{}, fmt.Errorf("%s of %s: %w", query.Method, query.Namespace, models.ErrNoOutput)
	}
	if err != nil {
		return domainRuntime.Output{}, err
	}

	from, isGone := query.Since-known.Start, false
	if query.Since == models.NewestOutput {
		from = part.Newest
	} else if from < 0 || from > keptOf(known) {
		from, isGone = 0, true
	}
	isRunning := isOpen(o.running[known.File])
	printed, err := part.Read(known.File, known.Freed, from, partSize, isRunning, known.Secrets)
	if err != nil {
		return domainRuntime.Output{}, err
	}
	return domainRuntime.Output{
		Text:    printed.Text,
		Next:    known.Start + printed.Next,
		Reset:   isGone,
		Running: isRunning,
	}, nil
}

func (o *output) newest(
	ns domain.Namespace,
	method string,
) (string, note.Note, error) {
	folder, err := o.folder()
	if err != nil {
		return "", note.Note{}, err
	}
	path := notePathIn(folder, ns, method)
	known, err := note.Load(path)
	return path, known, err
}

func (o *output) folder() (string, error) {
	logs, err := o.logs()
	if err != nil {
		return "", fmt.Errorf("output folder: %w", err)
	}
	return filepath.Join(logs, folderName), nil
}

func notePathIn(
	folder string,
	ns domain.Namespace,
	method string,
) string {
	return filepath.Join(folder, short(ns.String())+"."+short(method)+noteSuffix)
}

func short(
	name string,
) string {
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:6])
}

func following(
	notePath string,
	atLeast int64,
) (file string, start int64) {
	start = atLeast
	if before, err := note.Load(notePath); err == nil {
		start = max(start, before.Start+keptOf(before)+1)
	}
	return strings.TrimSuffix(notePath, noteSuffix) + "." + strconv.FormatInt(start, 10) + ".log", start
}

func (o *output) moveAll(
	folder string,
	from string,
	to string,
) error {
	files, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("move output: %w", err)
	}
	var refused error
	for _, file := range files {
		method, isFrom := strings.CutPrefix(file.Name(), from)
		if isFrom && strings.HasSuffix(method, noteSuffix) {
			refused = errors.Join(refused, move(filepath.Join(folder, file.Name()), filepath.Join(folder, to+method)))
		}
	}
	o.sweepUnnoted(folder)
	return refused
}

func move(
	from string,
	to string,
) error {
	moved, err := note.Load(from)
	if err != nil {
		return err
	}
	source := moved.File
	if _, err := os.Stat(source); errors.Is(err, os.ErrNotExist) {
		return os.Remove(from)
	}
	moved.File, moved.Start = following(to, moved.Start)
	if err := note.Save(to, moved); err != nil {
		return err
	}
	if err := os.Rename(source, moved.File); err != nil {
		return errors.Join(fmt.Errorf("move output: %w", err), os.Remove(to))
	}
	return os.Remove(from)
}

func sweep(
	folder string,
	prefix string,
) error {
	files, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("sweep output: %w", err)
	}
	var refused error
	for _, file := range files {
		if strings.HasPrefix(file.Name(), prefix) {
			refused = errors.Join(refused, os.Remove(filepath.Join(folder, file.Name())))
		}
	}
	return refused
}

func (o *output) sweepUnnoted(
	folder string,
) {
	files, _ := os.ReadDir(folder)
	for _, file := range files {
		numbered, isOutput := strings.CutSuffix(filepath.Join(folder, file.Name()), ".log")
		if !isOutput {
			continue
		}
		known, err := note.Load(strings.TrimSuffix(numbered, filepath.Ext(numbered)) + noteSuffix)
		isWanted := err == nil && known.File == numbered+".log"
		if !isWanted && !isOpen(o.running[numbered+".log"]) {
			_ = os.Remove(numbered + ".log")
		}
	}
}

func keptOf(
	known note.Note,
) int64 {
	info, err := os.Stat(known.File)
	if err != nil {
		return 0
	}
	return max(0, info.Size()-known.Freed)
}

func isNews(
	printed domainRuntime.Output,
) bool {
	return printed.Text != "" || printed.Reset || !printed.Running
}

func isOpen(
	ended <-chan struct{},
) bool {
	select {
	case <-ended:
		return false
	default:
		return ended != nil
	}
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

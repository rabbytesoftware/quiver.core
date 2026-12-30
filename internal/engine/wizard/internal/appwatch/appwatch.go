package appwatch

import (
	"context"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

const lookInterval = 5 * time.Second

type Library interface {
	WorkDirs(
		ctx context.Context,
	) map[domain.Namespace]string
	RecordOpened(
		ctx context.Context,
		ns domain.Namespace,
		workDir string,
		program wizrt.Identity,
	)
}

type Looks interface {
	WatchApps(
		ctx context.Context,
		library Library,
	)
	LookForApps(
		ctx context.Context,
	)
}

type AppWatch interface {
	Looks
	StopWatching(
		ctx context.Context,
	) error
}

type appWatch struct {
	appOf      func(ctx context.Context, workDir string) (string, error)
	openedFrom func(ctx context.Context, executables []string) (map[string]wizrt.Identity, error)
	watching   shutdown.Group
	mu         sync.Mutex
	library    Library
}

func New(
	appOf func(ctx context.Context, workDir string) (string, error),
	openedFrom func(ctx context.Context, executables []string) (map[string]wizrt.Identity, error),
) AppWatch {
	return &appWatch{appOf: appOf, openedFrom: openedFrom, watching: shutdown.NewGroup()}
}

func (w *appWatch) WatchApps(
	ctx context.Context,
	library Library,
) {
	w.mu.Lock()
	w.library = library
	w.mu.Unlock()

	w.LookForApps(ctx)
	w.watching.Go(ctx, func(ctx context.Context) {
		for tick.Pause(ctx, lookInterval) {
			w.LookForApps(ctx)
		}
	})
}

func (w *appWatch) StopWatching(
	ctx context.Context,
) error {
	return w.watching.Stop(ctx)
}

func (w *appWatch) LookForApps(
	ctx context.Context,
) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.library == nil {
		return
	}
	workDirs := w.library.WorkDirs(ctx)
	owners := w.ownersOf(ctx, workDirs)
	if len(owners) == 0 {
		return
	}
	opened, err := w.openedFrom(ctx, slices.Collect(maps.Keys(owners)))
	if err != nil {
		slog.WarnContext(ctx, "wizard: which apps are open can't be told", "err", err)
		return
	}
	for executable, program := range opened {
		owner := owners[executable][0]
		w.library.RecordOpened(ctx, owner, workDirs[owner], program)
	}
}

func (w *appWatch) ownersOf(
	ctx context.Context,
	workDirs map[domain.Namespace]string,
) map[string][]domain.Namespace {
	owners := make(map[string][]domain.Namespace, len(workDirs))
	for ns, workDir := range workDirs {
		app, err := w.appOf(ctx, workDir)
		if err != nil {
			continue
		}
		if executable, err := filepath.EvalSymlinks(app); err == nil {
			owners[executable] = append(owners[executable], ns)
		}
	}
	maps.DeleteFunc(owners, func(_ string, sharing []domain.Namespace) bool { return len(sharing) > 1 })
	return owners
}

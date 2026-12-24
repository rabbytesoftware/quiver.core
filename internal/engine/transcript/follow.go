package transcript

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/reading"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func (t *transcript) Follow(
	ctx context.Context,
	key Key,
	lines int,
) (Feed, error) {
	run, release, err := t.hold(key)
	if err != nil {
		return nil, fmt.Errorf("transcript: follow: %w", err)
	}

	kept, err := run.Last(t.tail(lines))
	if err != nil {
		release()
		return nil, fmt.Errorf("transcript: follow: %w", notRecorded(err))
	}
	return t.follow(ctx, run, kept, release), nil
}

func (t *transcript) follow(
	ctx context.Context,
	run archive.Run,
	kept recording.Kept,
	release func(),
) Feed {
	f := &feed{run: run.ID, parts: make(chan string)}
	started := t.work.Go(ctx, func(ctx context.Context) {
		err := reading.Follow(ctx, run, kept.Text, kept.Next, f.parts)
		release()
		f.end(err)
	})
	if !started {
		release()
		f.end(ErrStopped)
	}
	return f
}

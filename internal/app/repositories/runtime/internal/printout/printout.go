package printout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
)

const (
	lastLines = 20
	lastBytes = 4 << 10
)

type Printout interface {
	Output
	Open(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	) transcript.Sheet
	LastLines(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
		within transcript.Part,
	) string
	Close(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	)
	Resume(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	)
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	)
}

type printout struct {
	transcript transcript.Transcript
	runtimeOf  func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
}

func New(
	transcript transcript.Transcript,
	runtimeOf func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
) Printout {
	return &printout{transcript: transcript, runtimeOf: runtimeOf}
}

func (p *printout) Open(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
) transcript.Sheet {
	sheet, err := p.transcript.Open(ctx, transcript.Key{Owner: ns, Method: method, Run: executionID})
	if err != nil {
		slog.WarnContext(ctx, "runtime: output is dropped, its file can't be opened", "ns", ns, "method", method, "err", err)
	}
	return sheet
}

func (p *printout) LastLines(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
	within transcript.Part,
) string {
	if within.From == within.To {
		return ""
	}
	within.Lines, within.Bytes = lastLines, lastBytes
	last, err := p.transcript.Excerpt(ctx, transcript.Key{Owner: ns, Method: method, Run: executionID}, within)
	if err != nil && !errors.Is(err, transcript.ErrNotRecorded) {
		slog.WarnContext(ctx, "runtime: the last lines can't be read", "ns", ns, "method", method, "err", err)
	}
	return strings.ToValidUTF8(last.Text, "")
}

func (p *printout) Close(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
) {
	p.transcript.Close(ctx, transcript.Key{Owner: ns, Method: method, Run: executionID})
	if method == domain.MethodUninstall && p.isAbsent(ctx, ns) {
		p.Remove(ctx, ns)
	}
}

func (p *printout) Resume(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
) {
	err := p.transcript.Resume(ctx, transcript.Key{Owner: ns, Method: method, Run: executionID})
	if err != nil && !errors.Is(err, transcript.ErrNotRecorded) {
		slog.WarnContext(ctx, "runtime: keeping the output's limit again failed", "ns", ns, "method", method, "err", err)
	}
}

func (p *printout) Remove(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := p.transcript.Remove(ctx, ns); err != nil {
		slog.WarnContext(ctx, "runtime: removing the output failed", "ns", ns, "err", err)
	}
}

func (p *printout) ReadOutput(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.Output, error) {
	last, err := p.transcript.Tail(ctx, transcript.Key{Owner: ns, Method: method}, lines)
	if err != nil {
		return models.Output{}, fmt.Errorf("read output: %w", notFound(err))
	}
	rt, err := p.runtimeOf(ctx, ns)
	if err != nil {
		return models.Output{}, fmt.Errorf("read output: %w", err)
	}
	return models.Output{
		Method:      method,
		ExecutionID: last.Run,
		Text:        last.Text,
		Truncated:   last.Truncated,
		Running:     isGoing(rt, last.Run),
	}, nil
}

func (p *printout) FollowOutput(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.OutputFeed, error) {
	feed, err := p.transcript.Follow(ctx, transcript.Key{Owner: ns, Method: method}, lines)
	if err != nil {
		return models.OutputFeed{}, fmt.Errorf("follow output: %w", notFound(err))
	}
	return models.OutputFeed{Method: method, ExecutionID: feed.Run(), Text: feed.Parts(), Err: feed.Err}, nil
}

func (p *printout) RenameOutput(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := p.transcript.Rename(ctx, from, to); err != nil {
		return fmt.Errorf("rename output: %w", err)
	}
	return nil
}

func (p *printout) isAbsent(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	rt, err := p.runtimeOf(ctx, ns)
	return err == nil && (rt == nil || rt.State == domain.ArrowStateAbsent)
}

func isGoing(
	rt *domainRuntime.ArrowRuntime,
	executionID string,
) bool {
	if rt == nil {
		return false
	}
	if rt.SideRun != nil && rt.SideRun.ID == executionID {
		return true
	}
	run := rt.Run(executionID)
	return run != nil && !run.IsOver
}

func notFound(
	err error,
) error {
	if errors.Is(err, transcript.ErrNotRecorded) {
		return fmt.Errorf("%w: %w", apperrors.ErrOutputNotFound, err)
	}
	return err
}

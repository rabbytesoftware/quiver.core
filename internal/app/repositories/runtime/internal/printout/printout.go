package printout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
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
	) *os.File
	LastLines(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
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
	) string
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
	kept transcript.Transcript,
	runtimeOf func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
) Printout {
	return &printout{transcript: kept, runtimeOf: runtimeOf}
}

func (p *printout) Open(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
) *os.File {
	file, err := p.transcript.Open(ctx, transcript.Key{Owner: ns, Method: method, Run: executionID})
	if err != nil {
		slog.WarnContext(ctx, "runtime: output is dropped, its file can't be opened", "ns", ns, "method", method, "err", err)
		return nil
	}
	return file
}

func (p *printout) LastLines(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
) string {
	last, err := p.transcript.Tail(ctx, transcript.Key{Owner: ns, Method: method}, lastLines)
	if err != nil || last.Run != executionID {
		return ""
	}
	return lastPart(last.Text)
}

func (p *printout) Close(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
) {
	if err := p.transcript.Close(ctx, transcript.Key{Owner: ns, Method: method, Run: executionID}); err != nil {
		slog.WarnContext(ctx, "runtime: closing the output failed", "ns", ns, "method", method, "err", err)
	}
	if method == domain.MethodUninstall && p.isAbsent(ctx, ns) {
		p.Remove(ctx, ns)
	}
}

func (p *printout) Resume(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
) string {
	key, err := p.latest(ctx, transcript.Key{Owner: ns, Method: method, Run: executionID})
	if err == nil {
		err = p.transcript.Watch(ctx, key)
	}
	if err != nil && !errors.Is(err, transcript.ErrNotRecorded) {
		slog.WarnContext(ctx, "runtime: keeping the output's limit again failed", "ns", ns, "method", method, "err", err)
	}
	return key.Run
}

func (p *printout) latest(
	ctx context.Context,
	key transcript.Key,
) (transcript.Key, error) {
	if key.Run != "" {
		return key, nil
	}
	last, err := p.transcript.Tail(ctx, key, 0)
	key.Run = last.Run
	return key, err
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
	key := transcript.Key{Owner: ns, Method: method}
	last, err := p.transcript.Tail(ctx, key, 0)
	if err != nil {
		return models.OutputFeed{}, fmt.Errorf("follow output: %w", notFound(err))
	}
	key.Run = last.Run
	feed, err := p.transcript.Follow(ctx, key, lines)
	if err != nil {
		return models.OutputFeed{}, fmt.Errorf("follow output: %w", notFound(err))
	}
	return models.OutputFeed{Method: method, ExecutionID: last.Run, Text: feed.Parts(), Err: feed.Err}, nil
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
	isMain := rt.Execution != nil && rt.Execution.ID == executionID
	isBeside := rt.SideRun != nil && rt.SideRun.ID == executionID
	return isMain || isBeside
}

func lastPart(
	text string,
) string {
	if len(text) <= lastBytes {
		return text
	}
	return strings.ToValidUTF8(text[len(text)-lastBytes:], "")
}

func notFound(
	err error,
) error {
	if errors.Is(err, transcript.ErrNotRecorded) {
		return fmt.Errorf("%w: %w", apperrors.ErrOutputNotFound, err)
	}
	return err
}

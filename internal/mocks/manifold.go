package mocks

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/patience"
)

type Manifold struct {
	resolveArrowCalls  atomic.Int64
	snapshotCalls      atomic.Int64
	freshSnapshotCalls atomic.Int64

	ResolveArrowResult      *domain.Arrow
	ResolveArrowRaw         []byte
	ResolveArrowFilename    string
	ResolveArrowErr         error
	ResolveArrowAtResult    *domain.Arrow
	ResolveArrowAtRaw       []byte
	ResolveArrowAtFilename  string
	ResolveArrowAtErr       error
	ResolveCollectionResult *domain.Collection
	ResolveCollectionErr    error
	ParseCollectionResult   *domain.Collection
	ParseCollectionErr      error
	ParseArrowResult        *domain.Arrow
	// ParseArrowFn, when set, answers ParseArrow instead of ParseArrowResult,
	// so each call can return a fresh value as the real parser does.
	ParseArrowFn       func(data []byte) (*domain.Arrow, error)
	ParseArrowErr      error
	ListChannelsResult []manifold.ChannelInfo
	ListChannelsErr    error
	SnapshotResult     domain.RefSnapshot
	SnapshotErr        error
	// FreshSnapshotFn, when set, answers FreshSnapshot alone, so a test can
	// give the live remote a different view than the cached Snapshot.
	FreshSnapshotFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	ResolveArrowAtCommitResult   *domain.Arrow
	ResolveArrowAtCommitRaw      []byte
	ResolveArrowAtCommitFilename string
	ResolveArrowAtCommitErr      error

	StarsResult *int

	// ResolveArrowFunc, when set, answers per namespace so a test can make one
	// ref resolve while another misses.
	ResolveArrowFunc func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, []byte, string, error)

	// ResolveArrowAtFunc, when set, answers per (namespace, path) pair so a
	// test can capture or vary the path a caller supplies.
	ResolveArrowAtFunc func(
		ctx context.Context,
		ns domain.Namespace,
		path string,
	) (*domain.Arrow, []byte, string, error)

	// SnapshotFn, when set, answers per namespace so a test can move a ref
	// between calls.
	SnapshotFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	// ResolveArrowAtCommitFn, when set, answers per (namespace, ref, commit)
	// so a test can assert which ref and commit a caller fetched.
	ResolveArrowAtCommitFn func(
		ctx context.Context,
		ns domain.Namespace,
		ref string,
		commit string,
	) (*domain.Arrow, []byte, string, error)
}

func (m *Manifold) ResolveArrow(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	m.resolveArrowCalls.Add(1)
	if m.ResolveArrowFunc != nil {
		return m.ResolveArrowFunc(ctx, ns)
	}
	return m.ResolveArrowResult, m.ResolveArrowRaw, m.ResolveArrowFilename, m.ResolveArrowErr
}

func (m *Manifold) ResolveFoundArrow(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	return m.ResolveArrow(ctx, ns)
}

func (m *Manifold) Found() manifold.ArrowReader {
	return m
}

func (m *Manifold) Patient() manifold.Patient {
	return patience.New(m)
}

func (m *Manifold) ResolveArrowAt(
	ctx context.Context,
	ns domain.Namespace,
	path string,
) (*domain.Arrow, []byte, string, error) {
	if m.ResolveArrowAtFunc != nil {
		return m.ResolveArrowAtFunc(ctx, ns, path)
	}
	return m.ResolveArrowAtResult, m.ResolveArrowAtRaw, m.ResolveArrowAtFilename, m.ResolveArrowAtErr
}

func (m *Manifold) ParseCollection(
	_ []byte,
	_ domain.Namespace,
) (*domain.Collection, error) {
	return m.ParseCollectionResult, m.ParseCollectionErr
}

func (m *Manifold) ParseArrow(
	data []byte,
) (*domain.Arrow, error) {
	if m.ParseArrowFn != nil {
		return m.ParseArrowFn(data)
	}
	return m.ParseArrowResult, m.ParseArrowErr
}

func (m *Manifold) ResolveCollection(
	_ context.Context,
	_ domain.Namespace,
) (*domain.Collection, error) {
	return m.ResolveCollectionResult, m.ResolveCollectionErr
}

func (m *Manifold) ListChannels(
	_ context.Context,
	_ domain.Namespace,
) ([]manifold.ChannelInfo, error) {
	return m.ListChannelsResult, m.ListChannelsErr
}

func (m *Manifold) Snapshot(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RefSnapshot, error) {
	m.snapshotCalls.Add(1)
	if m.SnapshotFn != nil {
		return m.SnapshotFn(ctx, ns)
	}
	return m.SnapshotResult, m.SnapshotErr
}

func (m *Manifold) FreshSnapshot(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RefSnapshot, error) {
	m.freshSnapshotCalls.Add(1)
	if m.FreshSnapshotFn != nil {
		return m.FreshSnapshotFn(ctx, ns)
	}
	if m.SnapshotFn != nil {
		return m.SnapshotFn(ctx, ns)
	}
	return m.SnapshotResult, m.SnapshotErr
}

func (m *Manifold) ResolveArrowAtCommit(
	ctx context.Context,
	ns domain.Namespace,
	ref string,
	commit string,
) (*domain.Arrow, []byte, string, error) {
	if m.ResolveArrowAtCommitFn != nil {
		return m.ResolveArrowAtCommitFn(ctx, ns, ref, commit)
	}
	return m.ResolveArrowAtCommitResult, m.ResolveArrowAtCommitRaw, m.ResolveArrowAtCommitFilename, m.ResolveArrowAtCommitErr
}

func (m *Manifold) Stars(
	_ context.Context,
	_ domain.Namespace,
	known *int,
	checkedAt time.Time,
) (stars *int, askedAt time.Time, err error) {
	if m.StarsResult == nil {
		return known, checkedAt, nil
	}
	return m.StarsResult, time.Now(), nil
}

func (m *Manifold) ResolveArrowCalls() int {
	return int(m.resolveArrowCalls.Load())
}

func (m *Manifold) SnapshotCalls() int {
	return int(m.snapshotCalls.Load())
}

func (m *Manifold) FreshSnapshotCalls() int {
	return int(m.freshSnapshotCalls.Load())
}

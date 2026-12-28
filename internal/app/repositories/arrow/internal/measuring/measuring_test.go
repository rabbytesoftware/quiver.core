package measuring

import (
	"context"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

const (
	bare      = domain.Namespace("github.com/u/r")
	installed = domain.Namespace("github.com/u/r@stable")
	another   = domain.Namespace("github.com/u/r@nightly")
	absent    = domain.Namespace("github.com/u/absent@stable")
	forgotten = domain.Namespace("github.com/u/forgotten@stable")
)

var (
	now   = time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC)
	usage = diskusage.Usage{Bytes: 412345678, Files: 1204, MeasuredAt: now}
)

type answer struct {
	usage diskusage.Usage
	err   error
}

type bench struct {
	t         *testing.T
	axArrow   asynx.Asynx[domain.Arrow]
	folders   *folders
	measuring Measuring
}

func newBench(
	t *testing.T,
) *bench {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = es.Close() })
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	axArrow, err := asynx.New[domain.Arrow]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	b := &bench{t: t, axArrow: axArrow, folders: newFolders()}
	known := rows{bare: installed, installed: installed, another: another, absent: absent, forgotten: forgotten}
	b.measuring = New(known, axArrow, b.folders)
	b.send(arrowcmds.AddArrow{Namespace: absent})
	b.install(installed)
	b.install(another)
	return b
}

func (b *bench) install(
	ns domain.Namespace,
) {
	b.t.Helper()
	b.send(arrowcmds.AddArrow{Namespace: ns})
	_, err := b.axArrow.SendWait(context.Background(), arrowcmds.MarkInstalled{Namespace: ns, InstalledAt: now})
	require.NoError(b.t, err)
}

func (b *bench) send(
	command arrowcmds.AddArrow,
) {
	b.t.Helper()
	_, err := b.axArrow.SendWait(context.Background(), command)
	require.NoError(b.t, err)
}

func (b *bench) measure(
	ctx context.Context,
	ns domain.Namespace,
) <-chan answer {
	answers := make(chan answer, 1)
	go func() {
		got, err := b.measuring.MeasureUsage(ctx, ns)
		answers <- answer{usage: got, err: err}
	}()
	return answers
}

func TestMeasureUsage_AnswersAndStoresNothing(
	t *testing.T,
) {
	b := newBench(t)

	answers := b.measure(context.Background(), bare)
	assert.Equal(t, installed, <-b.folders.started)
	b.folders.answers <- usage

	assert.Equal(t, answer{usage: usage}, <-answers)
	row, err := b.axArrow.Get(context.Background(), installed.String())
	require.NoError(t, err)
	assert.Nil(t, row.Usage)
}

func TestMeasureUsage_IsRefused(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ns   domain.Namespace
		want error
	}{
		{name: "nothing is installed", ns: absent, want: apperrors.ErrStateViolation},
		{name: "not in the library", ns: "github.com/u/unknown@v1", want: apperrors.ErrNotFound},
		{name: "forgotten since its name was looked up", ns: forgotten, want: apperrors.ErrNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBench(t)

			_, err := b.measuring.MeasureUsage(context.Background(), tc.ns)

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, b.folders.started)
		})
	}
}

func TestMeasureUsage_AClientThatLeavesStopsTheWalk(
	t *testing.T,
) {
	b := newBench(t)
	ctx, leave := context.WithCancel(context.Background())

	answers := b.measure(ctx, installed)
	<-b.folders.started
	leave()

	require.ErrorIs(t, (<-answers).err, context.Canceled)
	assert.ErrorIs(t, <-b.folders.stopped, context.Canceled)
}

func TestMeasureUsage_AfterAStoppedWalkTheNextOneStartsAgain(
	t *testing.T,
) {
	b := newBench(t)
	ctx, leave := context.WithCancel(context.Background())
	left := b.measure(ctx, installed)
	<-b.folders.started
	leave()
	<-left
	<-b.folders.stopped

	answers := b.measure(context.Background(), installed)
	<-b.folders.started
	b.folders.answers <- usage

	assert.Equal(t, answer{usage: usage}, <-answers)
}

func TestMeasureUsage_TwoArrowsAreTwoWalks(
	t *testing.T,
) {
	b := newBench(t)

	first := b.measure(context.Background(), installed)
	second := b.measure(context.Background(), another)

	assert.ElementsMatch(t, []domain.Namespace{installed, another}, []domain.Namespace{<-b.folders.started, <-b.folders.started})
	b.folders.answers <- usage
	b.folders.answers <- usage
	assert.Equal(t, answer{usage: usage}, <-first)
	assert.Equal(t, answer{usage: usage}, <-second)
}

func TestStopMeasuring_EndsTheWalksAndStartsNoOther(
	t *testing.T,
) {
	b := newBench(t)
	answers := b.measure(context.Background(), installed)
	<-b.folders.started

	b.measuring.StopMeasuring(context.Background())

	require.ErrorIs(t, (<-answers).err, context.Canceled)
	_, err := b.measuring.MeasureUsage(context.Background(), installed)
	require.Error(t, err)
	assert.Empty(t, b.folders.started)
}

func (b *bench) record(
	measured diskusage.Usage,
) {
	b.t.Helper()
	recorded := make(chan error)
	go func() { recorded <- b.measuring.RecordUsage(context.Background(), installed) }()
	<-b.folders.started
	b.folders.answers <- measured
	require.NoError(b.t, <-recorded)
}

func TestRecordUsage_ANewerCountOfTheSameSizeIsKept(
	t *testing.T,
) {
	b := newBench(t)
	events, unsubscribe, err := b.axArrow.Listen("arrow.measured.*", 2)
	require.NoError(t, err)
	t.Cleanup(unsubscribe)
	later := usage
	later.MeasuredAt = now.Add(time.Hour)

	b.record(usage)
	b.record(later)

	assert.Equal(t, &usage, (<-events).Aggregate.Usage)
	assert.Equal(t, &later, (<-events).Aggregate.Usage)
}

func TestRecordUsage_OfARowThatIsGoneIsNothing(
	t *testing.T,
) {
	b := newBench(t)
	recorded := make(chan error)

	go func() { recorded <- b.measuring.RecordUsage(context.Background(), "github.com/u/gone@v1") }()
	b.folders.answers <- usage

	require.NoError(t, <-recorded)
}

func TestRecordUsage_SaysWhyItWasNotStored(
	t *testing.T,
) {
	b := newBench(t)
	require.NoError(t, b.axArrow.Shutdown(context.Background()))
	recorded := make(chan error)

	go func() { recorded <- b.measuring.RecordUsage(context.Background(), installed) }()
	b.folders.answers <- usage

	require.Error(t, <-recorded)
}

func TestRecordUsage_AfterMeasuringStoppedStoresNothing(
	t *testing.T,
) {
	b := newBench(t)
	b.measuring.StopMeasuring(context.Background())

	require.Error(t, b.measuring.RecordUsage(context.Background(), installed))
	assert.Empty(t, b.folders.started)
}

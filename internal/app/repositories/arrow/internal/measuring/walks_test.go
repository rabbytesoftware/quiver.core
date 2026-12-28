package measuring

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func TestMeasureUsage_ClientsAtOnceShareAWalkTheFirstOneMayLeave(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		ctx, leave := context.WithCancel(context.Background())
		first := b.measure(ctx, installed)
		synctest.Wait()
		second := b.measure(context.Background(), installed)
		synctest.Wait()

		leave()
		require.ErrorIs(t, (<-first).err, context.Canceled)
		b.folders.answers <- usage

		assert.Equal(t, answer{usage: usage}, <-second)
		assert.Len(t, b.folders.started, 1)
	})
}

func TestRecordUsage_NeverJoinsAWalkAClientBegan(
	t *testing.T,
) {
	b := newBench(t)
	halfUpdated := diskusage.Usage{Bytes: 1, Files: 1, MeasuredAt: now}
	held := b.folders.holdNext()
	client := b.measure(context.Background(), installed)
	<-b.folders.started

	b.record(usage)
	held <- halfUpdated

	assert.Equal(t, answer{usage: halfUpdated}, <-client)
	row, err := b.axArrow.Get(context.Background(), installed.String())
	require.NoError(t, err)
	assert.Equal(t, &usage, row.Usage)
}

func TestRecordUsage_AnOldWalkThatEndsLateDoesNotWin(
	t *testing.T,
) {
	b := newBench(t)
	b.record(usage)
	halfUpdated := diskusage.Usage{Bytes: 1, Files: 1, MeasuredAt: now.Add(time.Hour)}
	updated := diskusage.Usage{Bytes: usage.Bytes, Files: usage.Files, MeasuredAt: now.Add(2 * time.Hour)}
	held := b.folders.holdNext()
	late := make(chan error)
	go func() { late <- b.measuring.RecordUsage(context.Background(), installed) }()
	<-b.folders.started

	b.record(updated)
	held <- halfUpdated

	require.NoError(t, <-late)
	row, err := b.axArrow.Get(context.Background(), installed.String())
	require.NoError(t, err)
	assert.Equal(t, &updated, row.Usage)
}

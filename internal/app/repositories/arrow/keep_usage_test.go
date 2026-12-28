package arrow_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const ran = domain.Namespace("github.com/u/ran@stable")

type catalog struct {
	err      error
	recorded []domain.Namespace
}

func (c *catalog) RecordUsage(
	_ context.Context,
	ns domain.Namespace,
) error {
	c.recorded = append(c.recorded, ns)
	return c.err
}

type heldCatalog struct {
	asked chan struct{}
	ended chan error
}

func (c *heldCatalog) RecordUsage(
	ctx context.Context,
	_ domain.Namespace,
) error {
	c.asked <- struct{}{}
	<-ctx.Done()
	c.ended <- ctx.Err()
	return ctx.Err()
}

func endedRun(
	method string,
	outcome domainRuntime.ExecutionOutcome,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{Ref: ran, LastReturn: &domainRuntime.Return{Method: method, Outcome: outcome}}
}

func TestAfterRun_RecordsOnlyWhatChangedItsFolder(
	t *testing.T,
) {
	testCases := []struct {
		name string
		run  domainRuntime.ArrowRuntime
		err  error
		want []domain.Namespace
	}{
		{name: "never ran", run: domainRuntime.ArrowRuntime{Ref: ran}},
		{name: "an install", run: endedRun(domain.MethodInstall, domainRuntime.ExecutionOutcomeSuccess), want: []domain.Namespace{ran}},
		{name: "an update", run: endedRun(domain.MethodUpdate, domainRuntime.ExecutionOutcomeSuccess), want: []domain.Namespace{ran}},
		{
			name: "one that can't be kept", run: endedRun(domain.MethodUpdate, domainRuntime.ExecutionOutcomeSuccess),
			err: errors.New("no disk"), want: []domain.Namespace{ran},
		},
		{name: "a failed install", run: endedRun(domain.MethodInstall, domainRuntime.ExecutionOutcomeFailed)},
		{name: "a cancelled update", run: endedRun(domain.MethodUpdate, domainRuntime.ExecutionOutcomeCancelled)},
		{name: "an uninstall", run: endedRun(domain.MethodUninstall, domainRuntime.ExecutionOutcomeSuccess)},
		{name: "a start", run: endedRun(domain.MethodExecute, domainRuntime.ExecutionOutcomeSuccess)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, recordsAfter(tc.run, tc.err, tc.want))
		})
	}
}

func recordsAfter(
	run domainRuntime.ArrowRuntime,
	refusal error,
	want []domain.Namespace,
) func(*testing.T) {
	return func(t *testing.T) {
		cat := &catalog{err: refusal}

		arrow.NewKeepUsage(cat).AfterRun(context.Background(), run)
		synctest.Wait()

		assert.Equal(t, want, cat.recorded)
	}
}

func TestShutdown_EndsWhatIsBeingRecordedAndStartsNoOther(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		cat := &heldCatalog{asked: make(chan struct{}, 2), ended: make(chan error, 1)}
		usage := arrow.NewKeepUsage(cat)
		usage.AfterRun(context.Background(), endedRun(domain.MethodInstall, domainRuntime.ExecutionOutcomeSuccess))
		<-cat.asked

		err := usage.Shutdown(context.Background())
		usage.AfterRun(context.Background(), endedRun(domain.MethodUpdate, domainRuntime.ExecutionOutcomeSuccess))
		synctest.Wait()

		require.NoError(t, err)
		require.Len(t, cat.ended, 1)
		require.ErrorIs(t, <-cat.ended, context.Canceled)
		assert.Empty(t, cat.asked)
	})
}

func TestAfterAdoption_RecordsWhatWasPutThere(
	t *testing.T,
) {
	adopted := time.Date(2026, 12, 24, 21, 0, 0, 0, time.UTC)
	testCases := []struct {
		name  string
		arrow domain.Arrow
		want  []domain.Namespace
	}{
		{"it isn't installed", domain.Arrow{Namespace: ran}, nil},
		{"it was never measured", domain.Arrow{Namespace: ran, InstalledAt: adopted}, []domain.Namespace{ran}},
		{"it was measured before", domain.Arrow{Namespace: ran, InstalledAt: adopted, Usage: &diskusage.Usage{MeasuredAt: adopted.Add(-time.Hour)}}, []domain.Namespace{ran}},
		{"it was measured since", domain.Arrow{Namespace: ran, InstalledAt: adopted, Usage: &diskusage.Usage{MeasuredAt: adopted.Add(time.Hour)}}, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, adopting(tc.arrow, tc.want))
		})
	}
}

func adopting(
	adopted domain.Arrow,
	want []domain.Namespace,
) func(t *testing.T) {
	return func(t *testing.T) {
		kept := &catalog{}
		usage := arrow.NewKeepUsage(kept)

		require.NoError(t, usage.AfterAdding(t.Context(), adopted.Namespace, adopted))
		synctest.Wait()
		require.NoError(t, usage.AfterAdvancing(t.Context(), adopted.Namespace, &adopted))
		synctest.Wait()

		require.NoError(t, usage.Shutdown(t.Context()))
		assert.Equal(t, slices.Concat(want, want), kept.recorded)
	}
}

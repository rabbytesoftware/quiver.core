package wizard

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestWizard_EndProcess_EndsIt(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := newTestReq(newAwaiting(t).step)
	req.Method = domain.MethodExecute
	run := w.Start(t.Context(), req)

	process := awaitProgram(run, 1)
	assert.True(t, isRunning(w, process.ProcessID))
	require.NoError(t, w.EndProcess(context.Background(), process))

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, collectEvents(run).Outcome)
}

func TestWizard_Attach_ProcessEnds_OutcomeIsUnknown(
	t *testing.T,
) {
	ticker := newPushedTicker()
	w, err := New(nil, testExtractMaxBytes, ticker.set)
	require.NoError(t, err)
	child := startWaiter(t, os.Args[0])
	require.True(t, isRunning(w, child.process))

	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process}})
	ticker.ticks <- time.Time{}
	child.quit()
	close(ticker.ticks)

	<-attached.Done()
	assert.Equal(t, testRecord{Outcome: domainRuntime.ExecutionOutcomeUnknown}, collectEvents(attached))
	assert.False(t, isRunning(w, child.process))
}

func TestWizard_Attach_AnotherProcessHasTheNumber_EndsAtOnce(
	t *testing.T,
) {
	w := newTestWizard(t)
	child := startWaiter(t, os.Args[0])

	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: child.process.PID, Birth: "another"}}})

	<-attached.Done()
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, attached.Outcome())
	assert.True(t, isRunning(w, child.process))
}

func TestWizard_Shutdown_StopsFollowingWithoutSayingItEnded(
	t *testing.T,
) {
	ticker := newPushedTicker()
	w, err := New(nil, testExtractMaxBytes, ticker.set)
	require.NoError(t, err)
	child := startWaiter(t, os.Args[0])
	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process}})
	ticker.ticks <- time.Time{}

	require.NoError(t, w.Shutdown(t.Context()))

	<-ticker.stopped
	<-attached.Done()
	_, more := <-attached.Events()
	assert.False(t, more)
	assert.Empty(t, attached.Outcome())
	late := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process}})
	<-late.Done()
	assert.Empty(t, late.Outcome())
	assert.True(t, isRunning(w, child.process))
}

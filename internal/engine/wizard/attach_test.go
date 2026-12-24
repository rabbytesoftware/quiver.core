package wizard

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestWizard_Attach_ProcessEnds_OutcomeIsUnknown(
	t *testing.T,
) {
	ticker := newPushedTicker()
	w, err := New(nil, testExtractMaxBytes, ticker.set)
	require.NoError(t, err)
	child := startWaiter(t, os.Args[0])
	require.True(t, w.IsSameProcess(child.process))

	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process}})
	ticker.ticks <- time.Time{}
	child.quit()
	close(ticker.ticks)

	<-attached.Done()
	assert.Equal(t, testRecord{Outcome: domainRuntime.ExecutionOutcomeUnknown}, collectEvents(attached))
	assert.False(t, w.IsSameProcess(child.process))
}

func TestWizard_Attach_ProgramEnds_NamesTheBrowserThatIsLeft(
	t *testing.T,
) {
	w := newTestWizard(t)
	child, browser := startWaiter(t, os.Args[0]), startWaiter(t, os.Args[0])
	spared := []domainRuntime.ProcessID{browser.process}

	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process, Spared: spared}})
	child.quit()

	assert.Equal(t, testRecord{Left: spared, Outcome: domainRuntime.ExecutionOutcomeUnknown}, collectEvents(attached))
}

func TestWizard_Attach_AnotherProcessHasTheNumber_EndsAtOnce(
	t *testing.T,
) {
	w := newTestWizard(t)
	child := startWaiter(t, os.Args[0])

	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: child.process.PID, Birth: "another"}}})

	<-attached.Done()
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, attached.Outcome())
	assert.True(t, w.IsSameProcess(child.process))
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
	assert.True(t, w.IsSameProcess(child.process))
}

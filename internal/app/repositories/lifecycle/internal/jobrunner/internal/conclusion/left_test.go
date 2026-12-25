package conclusion_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/conclusion"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type adoptingCore struct {
	*core

	isAdopted   bool
	isUndecided bool
}

func (a *adoptingCore) IsAdopted(
	downloadjob.Job,
) bool {
	return a.isAdopted
}

func (a *adoptingCore) IsDecided(
	downloadjob.Job,
) bool {
	return !a.isUndecided
}

func TestConcludeLeft(
	t *testing.T,
) {
	own := downloadjob.Job{ID: "a", Namespace: stable, Verb: downloadjob.VerbUpdate}
	cutOff := map[domain.Namespace]*domainRuntime.ArrowRuntime{stable: {State: domain.ArrowStateReady}}
	ended := map[domain.Namespace]*domainRuntime.ArrowRuntime{stable: endedWell()}
	tests := []struct {
		name    string
		core    adoptingCore
		calls   []string
		outcome downloadjob.Stage
		err     error
	}{
		{name: "another arrow that was cut off", core: adoptingCore{core: &core{runtimes: cutOff}}, calls: []string{"restore"}, outcome: downloadjob.StageFailed},
		{name: "another arrow that ended well", core: adoptingCore{core: &core{runtimes: ended}}, calls: []string{"record"}, outcome: downloadjob.StageDone},
		{name: "core's own row, whose end nobody wrote", core: adoptingCore{core: &core{runtimes: cutOff}, isAdopted: true}, calls: []string{"record"}, outcome: downloadjob.StageDone},
		{name: "core's own row, which can still be taken back", core: adoptingCore{core: &core{runtimes: ended}, isAdopted: true, isUndecided: true}, err: conclusion.ErrUndecided},
		{name: "core's own row, reset meanwhile", core: adoptingCore{core: &core{}, isAdopted: true, isUndecided: true}, calls: []string{"restore"}, outcome: downloadjob.StageFailed},
		{name: "core's own row runs another build", core: adoptingCore{core: &core{runtimes: ended, workErr: apperrors.ErrInterrupted}, isAdopted: true}, calls: []string{"record"}, outcome: downloadjob.StageFailed},
		{name: "core's own row can't be decoded", core: adoptingCore{core: &core{readErr: apperrors.ErrStateUnreadable}, isAdopted: true}, calls: []string{"restore"}, outcome: downloadjob.StageFailed},
		{name: "core's own row can't be read just now", core: adoptingCore{core: &core{readErr: assert.AnError}, isAdopted: true}, err: assert.AnError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			concluders := map[downloadjob.Verb]conclusion.Concluder{downloadjob.VerbUpdate: &tt.core}

			err := conclusion.New(tt.core, tt.core, concluders).ConcludeLeft(t.Context(), own)

			require.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.calls, tt.core.calls)
			assert.Equal(t, tt.outcome, outcomeOf(tt.core.ending))
		})
	}
}

func outcomeOf(
	ending *downloadjob.Ending,
) downloadjob.Stage {
	if ending == nil {
		return ""
	}
	return ending.Outcome
}

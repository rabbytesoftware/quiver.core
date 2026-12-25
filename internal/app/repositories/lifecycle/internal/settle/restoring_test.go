package settle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type drops struct {
	log     *callLog
	refused error
}

func (d *drops) Arm() {
	d.log.add("look again")
}

func (d *drops) Restore(
	_ context.Context,
	replaced domain.Arrow,
	installed domain.Arrow,
) error {
	d.log.add("give names back to what is needed by " + installed.Namespace.String() + ", from " + replaced.Namespace.String())
	return d.refused
}

func settlerWith(
	log *callLog,
	arrow *mocks.MockArrow,
	runtime *mocks.MockRuntime,
	dropped *drops,
	kept *mocks.Manifests,
) Settler {
	targets := bracket.NewTargets()
	targets.Put(rollingRow, rollingTarget())
	dropped.log = log
	return New(arrow, runtime, targets, mocks.NewCommits(), kept, dropped)
}

func TestOnUpdateEnded_OnlyAFailureGivesNamesBackAndBothLook(
	t *testing.T,
) {
	const givenBack = "give names back to what is needed by " + string(rollingRow) + ", from " + string(rollingRow)
	testCases := []struct {
		name    string
		outcome domainRuntime.ExecutionOutcome
		unmoved bool
		want    []string
		not     string
	}{
		{"a success that is recorded", domainRuntime.ExecutionOutcomeSuccess, true, []string{"look again"}, givenBack},
		{"a success that can't be recorded", domainRuntime.ExecutionOutcomeSuccess, false, []string{givenBack, "restore c1", "look again"}, "advance c2"},
		{"a failure", domainRuntime.ExecutionOutcomeFailed, true, []string{givenBack, "restore c1", "look again"}, "advance c2"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow, runtime, log := commitFixture(tc.unmoved, nil)
			settler := settlerWith(log, arrow, runtime, &drops{}, &mocks.Manifests{})
			settled, stop := settler.Outcome(rollingRow)
			defer stop()

			settler.OnUpdateEnded(t.Context(), updateEnded(rollingRow, tc.outcome))
			<-settled

			assert.Subset(t, log.all(), tc.want)
			assert.NotContains(t, log.all(), tc.not)
		})
	}
}

func TestRestoreInterrupted_NamesThatCannotBeGivenBackDoNotHoldUpTheManifest(
	t *testing.T,
) {
	arrow, runtime, log := commitFixture(true, nil)
	forgotten := 0
	kept := &mocks.Manifests{}
	kept.ForgetInstalledFn = func(domain.Namespace) error {
		forgotten++
		return nil
	}

	require.NoError(t, settlerWith(log, arrow, runtime, &drops{refused: assert.AnError}, kept).RestoreInterrupted(t.Context(), rollingRow))

	assert.Equal(t, 1, forgotten)
	assert.Contains(t, log.all(), "give names back to what is needed by "+string(rollingRow)+", from "+string(rollingRow))
}

func TestRecord_LooksAgain(
	t *testing.T,
) {
	arrow, runtime, log := commitFixture(true, nil)

	require.NoError(t, settlerWith(log, arrow, runtime, &drops{}, &mocks.Manifests{}).Record(t.Context(), rollingRow, rollingTarget()))

	assert.Contains(t, log.all(), "look again")
}

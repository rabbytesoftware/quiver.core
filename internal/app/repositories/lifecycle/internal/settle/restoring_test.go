package settle

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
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
	installed manifest.Fetched,
) error {
	d.log.add("give names back to " + fmt.Sprint(installed.Needs) + ", from " + replaced.Namespace.String())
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
	const givenBack = "give names back to [lib], from " + string(rollingRow)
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
	assert.Contains(t, log.all(), "give names back to [lib], from "+string(rollingRow))
}

func TestRecord_LooksAgain(
	t *testing.T,
) {
	arrow, runtime, log := commitFixture(true, nil)

	require.NoError(t, settlerWith(log, arrow, runtime, &drops{}, &mocks.Manifests{}).Record(t.Context(), rollingRow, rollingTarget()))

	assert.Contains(t, log.all(), "look again")
}

const (
	gained  = domain.Namespace("github.com/user/new@v1")
	dropped = domain.Namespace("github.com/user/old@v1")
)

type settling struct {
	outcome domainRuntime.ExecutionOutcome
	pending domainRuntime.DepSyncInfo
	moved   bool
	broken  map[string]error
}

func (s settling) settler() (
	Settler,
	*[]domainRuntime.DepSyncInfo,
) {
	arrow, runtime, log := commitFixture(!s.moved, nil)
	get := arrow.GetFn
	arrow.GetFn = func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error) {
		if s.broken["row"] != nil {
			return nil, s.broken["row"]
		}
		return get(ctx, ns)
	}
	runtime.GetRuntimeFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{Ref: ns, PendingDepSync: &s.pending}, s.broken["runtime"]
	}
	settled := &[]domainRuntime.DepSyncInfo{}
	runtime.SettleDepSyncFn = func(
		_ context.Context,
		_ domain.Namespace,
		pending domainRuntime.DepSyncInfo,
	) error {
		*settled = append(*settled, pending)
		return s.broken["settle"]
	}
	return settlerWith(log, arrow, runtime, &drops{}, &mocks.Manifests{}), settled
}

func TestOnUpdateEnded_WhatIsRecordedOfItsDependencies(
	t *testing.T,
) {
	const succeeded, failed = domainRuntime.ExecutionOutcomeSuccess, domainRuntime.ExecutionOutcomeFailed
	disk := errors.New("disk full")
	names := []domain.Namespace{gained, dropped}
	inPlace := domainRuntime.DepSyncInfo{KeptDeps: names}
	touched := domainRuntime.DepSyncInfo{RemovedDeps: names}
	nothing := domainRuntime.DepSyncInfo{}
	testCases := map[string]struct {
		given settling
		want  []domainRuntime.DepSyncInfo
	}{
		"the update is in place": {
			settling{outcome: succeeded, pending: inPlace},
			[]domainRuntime.DepSyncInfo{nothing},
		},
		"its files are in place and its target moved meanwhile": {
			settling{outcome: succeeded, pending: inPlace, moved: true},
			[]domainRuntime.DepSyncInfo{},
		},
		"its steps failed": {
			settling{outcome: failed, pending: touched},
			[]domainRuntime.DepSyncInfo{nothing},
		},
		"its steps failed after an update whose commit failed": {
			settling{outcome: failed, pending: domainRuntime.DepSyncInfo{RemovedDeps: names, KeptDeps: names[:1]}},
			[]domainRuntime.DepSyncInfo{{KeptDeps: names[:1]}},
		},
		"the old version can't be put back": {
			settling{outcome: failed, pending: touched, broken: map[string]error{"row": disk}},
			[]domainRuntime.DepSyncInfo{},
		},
		"what a failed update touched can't be read": {
			settling{outcome: failed, pending: touched, broken: map[string]error{"runtime": disk}},
			[]domainRuntime.DepSyncInfo{},
		},
		"the end can't be recorded": {
			settling{outcome: succeeded, pending: inPlace, broken: map[string]error{"settle": disk}},
			[]domainRuntime.DepSyncInfo{nothing},
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			settler, settled := tc.given.settler()
			ended, stop := settler.Outcome(rollingRow)
			defer stop()

			settler.OnUpdateEnded(t.Context(), updateEnded(rollingRow, tc.given.outcome))
			<-ended

			assert.Equal(t, tc.want, *settled)
		})
	}
}

func TestSettler_AnUpdateThatWasCutOffSettlesItsDependencies(
	t *testing.T,
) {
	testCases := map[string]func(
		settler Settler,
	) error{
		"its steps didn't end well": func(
			settler Settler,
		) error {
			return settler.RestoreInterrupted(t.Context(), rollingRow)
		},
		"its steps ended well": func(
			settler Settler,
		) error {
			return settler.Record(t.Context(), rollingRow, rollingTarget())
		},
		"it was given up": func(
			settler Settler,
		) error {
			settler.RestoreAbandoned(t.Context(), rollingRow)
			return nil
		},
	}
	for name, conclude := range testCases {
		t.Run(name, func(t *testing.T) {
			settler, settled := settling{pending: domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{gained, dropped}}}.settler()

			require.NoError(t, conclude(settler))

			assert.Equal(t, []domainRuntime.DepSyncInfo{{}}, *settled)
		})
	}
}

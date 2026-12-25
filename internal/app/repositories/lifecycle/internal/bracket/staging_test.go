package bracket

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const droppedLibrary = domain.Namespace("github.com/acme/library@v1.*")

type drops struct {
	log     *callLog
	refused string
}

func (d drops) Mark(
	_ context.Context,
	ns domain.Namespace,
	_ domain.Arrow,
) ([]domain.Namespace, error) {
	return []domain.Namespace{droppedLibrary}, d.note("mark", []domain.Namespace{ns})
}

func (d drops) Yield(
	_ context.Context,
	dropped []domain.Namespace,
	gained []domain.Namespace,
) error {
	return d.note("yield", append(slices.Clone(dropped), gained...))
}

func (d drops) Return(
	_ context.Context,
	target domain.Arrow,
) error {
	return d.note("return", []domain.Namespace{target.Namespace})
}

func (d drops) NeededBefore(
	_ context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return []domain.Namespace{droppedLibrary}, d.note("what is meant", []domain.Namespace{ns})
}

func (d drops) InstalledVersions(
	_ context.Context,
	arrows []domain.Namespace,
) ([]domain.Namespace, error) {
	return arrows, d.note("other versions", arrows)
}

func (d drops) HoldLook() (release func()) {
	d.log.add("hold the look")
	return func() { d.log.add("release the look") }
}

func (d drops) note(
	call string,
	rows []domain.Namespace,
) error {
	noted := fmt.Sprint(call, rows)
	d.log.add(noted)
	if noted == d.refused {
		return assert.AnError
	}
	return nil
}

func TestStage_WhatIsDroppedIsMarkedBeforeAndMakesWayAfter(
	t *testing.T,
) {
	const (
		marked  = "mark[" + string(rollingRow) + "]"
		yielded = "yield[" + string(droppedLibrary) + " github.com/acme/library@v2.*]"
	)
	testCases := []struct {
		name    string
		refused string
		want    []string
		err     error
	}{
		{"all goes well", "", []string{marked, "stage c2", yielded}, nil},
		{"a mark can't be written", marked, []string{marked}, assert.AnError},
		{"the names can't be moved", yielded, []string{marked, "stage c2", yielded}, assert.AnError},
		{"the manifest can't be written", "stage", []string{marked, "stage c2"}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			log := &callLog{}

			_, err := stagingWith(log, tc.refused).stage(t.Context(), rollingRow, &domain.Arrow{}, manifest.Fetched{Arrow: &domain.Arrow{Namespace: rollingRow}})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, log.all())
		})
	}
}

func stagingWith(
	log *callLog,
	refused string,
) *updater {
	arrow := &mocks.MockArrow{StageTargetFn: func(
		_ context.Context,
		_ domain.Namespace,
		target manifest.Fetched,
	) (*domain.Arrow, error) {
		log.add("stage c2")
		if refused == "stage" {
			return nil, assert.AnError
		}
		return target.Arrow, nil
	}}
	graph := &mocks.MockGraph{DiffDepsFn: func(
		*domain.Arrow,
		*domain.Arrow,
	) models.DepDiff {
		return models.DepDiff{Constrained: []models.ConstrainedDep{{
			Namespace: droppedLibrary.BareNamespace(), OldConstraint: "v1.*", NewConstraint: "v2.*",
		}}}
	}}
	return &updater{updatePlanner: &updatePlanner{arrow: arrow, graph: graph}, drops: drops{log: log, refused: refused}}
}

func TestCarryOut_TheLookWaitsUntilTheUpdateHasEnded(
	t *testing.T,
) {
	f, log := availableFixture(domain.ArrowStateReady), &callLog{}
	uc := f.usecase()
	carrying := uc.updater.(*updater)
	carrying.drops, carrying.look, carrying.library = drops{log: log}, drops{log: log}, drops{log: log}
	f.runtime.BeginUpdateFn = func(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error {
		log.add("begun")
		uc.targets.Put(order.Namespace, rollingTarget())
		uc.onUpdateEnded(ctx, updateEnded(order.Namespace, domainRuntime.ExecutionOutcomeSuccess))
		return nil
	}

	require.NoError(t, carrying.CarryOut(t.Context(), updateJob(rollingRow, rollingTarget(), nil)))

	assert.Equal(t, []string{"hold the look", "what is meant[" + string(rollingRow) + "]", "other versions[]", "mark[" + string(rollingRow) + "]", "yield[" + string(droppedLibrary) + "]", "return[" + string(rollingRow) + "]", "begun", "release the look"}, log.all())
}

func TestCarryOut_TheLookGoesOnAfterAFailure(
	t *testing.T,
) {
	testCases := []struct {
		refused string
		want    []string
	}{
		{"what is meant[" + string(rollingRow) + "]", []string{"hold the look", "what is meant[" + string(rollingRow) + "]", "release the look"}},
		{"other versions[]", []string{"hold the look", "what is meant[" + string(rollingRow) + "]", "other versions[]", "release the look"}},
		{"return[" + string(rollingRow) + "]", []string{
			"hold the look", "what is meant[" + string(rollingRow) + "]", "other versions[]", "mark[" + string(rollingRow) + "]", "yield[" + string(droppedLibrary) + "]", "return[" + string(rollingRow) + "]", "release the look",
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.refused, func(t *testing.T) {
			f, log := availableFixture(domain.ArrowStateReady), &callLog{}
			carrying := f.usecase().updater.(*updater)
			noting := drops{log: log, refused: tc.refused}
			carrying.drops, carrying.look, carrying.library = noting, noting, noting

			require.ErrorIs(t, carrying.CarryOut(t.Context(), updateJob(rollingRow, rollingTarget(), nil)), assert.AnError)

			assert.Equal(t, tc.want, log.all())
		})
	}
}

func TestKeepInstalled_KeepsWhatWasNeededAndWhatMakesWay(
	t *testing.T,
) {
	f, kept := availableFixture(domain.ArrowStateReady), manifest.Fetched{}
	f.arrow.InstalledManifestFn = func(
		context.Context,
		domain.Namespace,
	) (manifest.Fetched, error) {
		return manifest.Fetched{Raw: []byte("installed")}, nil
	}
	uc := f.usecase()
	uc.kept.KeepInstalledFn = func(
		_ domain.Namespace,
		installed manifest.Fetched,
	) error {
		kept = installed
		return nil
	}
	keeping := uc.updater.(*updater)
	keeping.library = drops{log: &callLog{}}
	keeping.graph = &mocks.MockGraph{DiffDepsFn: func(
		*domain.Arrow,
		*domain.Arrow,
	) models.DepDiff {
		return models.DepDiff{Added: []domain.DependencyEdge{{Namespace: droppedLibrary}}}
	}}

	require.NoError(t, keeping.keepInstalled(t.Context(), &domain.Arrow{Namespace: rollingRow}, manifest.Fetched{Arrow: &domain.Arrow{}}))

	assert.Equal(t, manifest.Fetched{
		Raw: []byte("installed"), Needs: []domain.Namespace{droppedLibrary}, Aside: []domain.Namespace{droppedLibrary},
	}, kept)
}

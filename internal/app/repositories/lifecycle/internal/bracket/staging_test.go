package bracket

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const droppedLibrary = domain.Namespace("github.com/acme/library@v1.*")

type drops struct {
	log     *callLog
	refused string
}

func (d drops) Mark(
	_ context.Context,
	lost []domain.Namespace,
	_ *domain.Arrow,
) ([]domain.Namespace, error) {
	return lost, d.note("mark", lost)
}

func (d drops) Yield(
	_ context.Context,
	dropped []domain.Namespace,
) error {
	return d.note("yield", dropped)
}

func (d drops) note(
	call string,
	rows []domain.Namespace,
) error {
	if !slices.Equal(rows, []domain.Namespace{droppedLibrary}) {
		return assert.AnError
	}
	d.log.add(call)
	if call == d.refused {
		return assert.AnError
	}
	return nil
}

func TestStage_WhatIsDroppedIsMarkedBeforeAndMakesWayAfter(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		refused string
		want    []string
		err     error
	}{
		{"all goes well", "", []string{"mark", "stage c2", "yield"}, nil},
		{"a mark can't be written", "mark", []string{"mark"}, assert.AnError},
		{"the names can't be moved", "yield", []string{"mark", "stage c2", "yield"}, assert.AnError},
		{"the manifest can't be written", "stage", []string{"mark", "stage c2"}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			log := &callLog{}

			_, err := stagingWith(log, tc.refused).stage(t.Context(), rollingRow, &domain.Arrow{}, manifest.Fetched{Arrow: &domain.Arrow{}})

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

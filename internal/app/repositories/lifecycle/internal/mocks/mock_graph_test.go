package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	shop  = domain.Namespace("github.com/u/shop@v1")
	redis = domain.Namespace("github.com/u/redis@v7")
)

func answerRedis(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return []domain.Namespace{redis}, assert.AnError
}

func TestMockGraph_AnswersWhatItIsGiven(
	t *testing.T,
) {
	quiet := &mocks.MockGraph{}
	answering := &mocks.MockGraph{
		GetDependentsFn: answerRedis, GetVersionDependentsFn: answerRedis,
		ServicesFn: answerRedis, ServiceDependentsFn: answerRedis,
		ResolveFn: func(
			context.Context,
			domain.Namespace,
		) (models.Plan, error) {
			return models.Plan{{Namespace: redis}}, nil
		},
		DiffDepsFn: func(
			*domain.Arrow,
			*domain.Arrow,
		) models.DepDiff {
			return models.DepDiff{Added: []domain.Namespace{redis}}
		},
		DeclaredFn: func(
			*domain.Arrow,
		) []domain.Namespace {
			return []domain.Namespace{redis}
		},
	}

	for _, ask := range []func(
		g *mocks.MockGraph,
	) ([]domain.Namespace, error){
		func(g *mocks.MockGraph) ([]domain.Namespace, error) { return g.GetDependents(t.Context(), shop) },
		func(g *mocks.MockGraph) ([]domain.Namespace, error) { return g.GetVersionDependents(t.Context(), shop) },
		func(g *mocks.MockGraph) ([]domain.Namespace, error) { return g.Services(t.Context(), shop) },
		func(g *mocks.MockGraph) ([]domain.Namespace, error) { return g.ServiceDependents(t.Context(), shop) },
	} {
		got, err := ask(answering)
		assert.Equal(t, []domain.Namespace{redis}, got)
		assert.ErrorIs(t, err, assert.AnError)
		got, err = ask(quiet)
		assert.Empty(t, got)
		assert.NoError(t, err)
	}
	plan, err := answering.Resolve(t.Context(), shop)
	assert.NoError(t, err)
	assert.Equal(t, models.Plan{{Namespace: redis}}, plan)
	assert.Equal(t, models.DepDiff{Added: []domain.Namespace{redis}}, answering.DiffDeps(nil, nil))
	assert.Equal(t, []domain.Namespace{redis}, answering.Declared(nil))
	assert.Equal(t, models.DepDiff{}, quiet.DiffDeps(nil, nil))
	assert.Empty(t, quiet.Declared(nil))
}

package bound

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind/internal/binder"
)

type agg struct{ N int }

type refusing struct{}

func (refusing) Erase(
	context.Context,
	string,
) error {
	return assert.AnError
}

type erasing struct{}

func (erasing) Erase(
	context.Context,
	string,
) error {
	return nil
}

type parking struct {
	asynx.Asynx[agg]
	parked bool
	cause  error
}

func (p *parking) ResumeDeliveries(
	context.Context,
) error {
	return assert.AnError
}

func (p *parking) InspectDelivery(
	string,
) asynxModels.DeliveryStatus {
	return asynxModels.DeliveryStatus{Parked: p.parked, Cause: p.cause}
}

func TestErase_WhatWaitsForAnotherAggregateIsNotItsFailure(
	t *testing.T,
) {
	erase := func(
		waiting *parking,
	) error {
		return New[agg](waiting, binder.New[agg](), nil, erasing{}).Erase(t.Context(), "a")
	}

	require.NoError(t, erase(&parking{}))
	require.ErrorIs(t, erase(&parking{parked: true, cause: assert.AnError}), assert.AnError)
	require.ErrorIs(t, erase(&parking{parked: true}), asynxModels.ErrDeliveryParked)
}

func TestBound_ForwardsToItsBinderAndHostsDB(
	t *testing.T,
) {
	router := binder.New[agg]()
	b := New[agg](nil, router, nil, refusing{})

	require.NoError(t, b.Durable("thing.*", func(context.Context, asynxModels.Event[agg]) error { return nil }))
	require.NoError(t, b.Sync("thing.*", func(context.Context, asynxModels.Tx, asynxModels.Event[agg]) error { return nil }))
	assert.Nil(t, b.Host())
	require.ErrorIs(t, b.Erase(t.Context(), "a"), assert.AnError)

	done := make(chan error, 1)
	go func() {
		done <- router.DispatchDurable(context.Background(), asynxModels.Event[agg]{EventName: "thing.x"})
	}()
	b.Ready()
	require.NoError(t, <-done)
}

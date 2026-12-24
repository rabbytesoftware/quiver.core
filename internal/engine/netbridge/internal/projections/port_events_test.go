package projections

import (
	"bytes"
	"context"
	"errors"
	"log"
	"log/slog"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

func TestHandlePortEvent(
	t *testing.T,
) {
	before := ports.PortAllocation{Port: 8080, Protocol: netbridge.ProtocolTCP, OwnerKey: "owner-1"}
	after := ports.PortAllocation{Port: 8080, Protocol: netbridge.ProtocolTCP, OwnerKey: "owner-2", Name: "GAME_PORT", Open: true}
	testCases := []struct {
		event string
		want  *ports.PortAllocation
	}{
		{event: ports.EventAllocated, want: &after},
		{event: ports.EventReassigned, want: &after},
		{event: ports.EventOpened, want: &after},
		{event: ports.EventClosed, want: &after},
		{event: ports.EventDeallocated},
		{event: "port.UnknownEvent", want: &before},
	}

	for _, tc := range testCases {
		t.Run(tc.event, func(t *testing.T) {
			rm := mocks.NewStubReadModel()
			require.NoError(t, rm.Save(context.Background(), before))

			HandlePortEvent(rm)(context.Background(), asynxModels.Event[ports.PortAllocation]{
				EventName:         tc.event,
				Aggregate:         after,
				PreviousAggregate: before,
			})

			saved, err := rm.FindByPort(context.Background(), before.Port)
			require.NoError(t, err)
			assert.Equal(t, tc.want, saved)
		})
	}
}

type stubHostedStore struct {
	store.HostedPortStore
	saved   []ports.PortAllocation
	deleted []int
	err     error
}

func (s *stubHostedStore) SaveTx(_ context.Context, _ asynxModels.Tx, a ports.PortAllocation) error {
	s.saved = append(s.saved, a)
	return s.err
}

func (s *stubHostedStore) DeleteTx(_ context.Context, _ asynxModels.Tx, port int) error {
	s.deleted = append(s.deleted, port)
	return s.err
}

func TestSyncPortEvent(
	t *testing.T,
) {
	boom := errors.New("boom")
	testCases := []struct {
		name        string
		event       string
		storeErr    error
		wantSaved   int
		wantDeleted int
		wantErr     error
	}{
		{name: "allocated saves", event: ports.EventAllocated, wantSaved: 1},
		{name: "reassigned saves", event: ports.EventReassigned, wantSaved: 1},
		{name: "opened saves", event: ports.EventOpened, wantSaved: 1},
		{name: "closed saves", event: ports.EventClosed, wantSaved: 1},
		{name: "deallocated deletes the previous port", event: ports.EventDeallocated, wantDeleted: 1},
		{name: "other event ignored", event: "port.Other"},
		{name: "store error aborts", event: ports.EventAllocated, storeErr: boom, wantSaved: 1, wantErr: boom},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			st := &stubHostedStore{err: tc.storeErr}
			err := SyncPortEvent(st)(context.Background(), nil, asynxModels.Event[ports.PortAllocation]{
				EventName:         tc.event,
				Aggregate:         ports.PortAllocation{Port: 7},
				PreviousAggregate: ports.PortAllocation{Port: 7},
			})
			assert.Equal(t, tc.wantErr, err)
			assert.Len(t, st.saved, tc.wantSaved)
			assert.Len(t, st.deleted, tc.wantDeleted)
		})
	}
}

func captureLog(
	t *testing.T,
) *bytes.Buffer {
	t.Helper()
	logged, earlier, writer, flags := &bytes.Buffer{}, slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	t.Cleanup(func() {
		slog.SetDefault(earlier)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	return logged
}

func TestHandlePortEvent_AFailedWriteIsLogged(
	t *testing.T,
) {
	logged := captureLog(t)
	boom := errors.New("disk gone")
	broken := &mocks.BrokenReadModel{Err: boom}

	for _, event := range []string{ports.EventAllocated, ports.EventDeallocated} {
		logged.Reset()

		HandlePortEvent(broken)(t.Context(), asynxModels.Event[ports.PortAllocation]{AggregateID: "8080", EventName: event})

		assert.Contains(t, logged.String(), event)
		assert.Contains(t, logged.String(), boom.Error())
	}
}

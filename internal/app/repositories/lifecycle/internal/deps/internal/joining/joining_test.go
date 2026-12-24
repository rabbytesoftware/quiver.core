package joining_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/joining"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	declared = domain.Namespace("github.com/acme/maps")
	mapsRow  = domain.Namespace("github.com/acme/maps@stable")
)

type library struct {
	row     domain.Arrow
	waits   bool
	failing string
	calls   []string
}

func (l *library) called(
	call string,
) error {
	l.calls = append(l.calls, call)
	if l.failing == call {
		return assert.AnError
	}
	return nil
}

func (l *library) Get(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return &l.row, l.called("read")
}

func (l *library) AddDependency(
	context.Context,
	domain.Namespace,
) (domain.Namespace, error) {
	return mapsRow, l.called("add")
}

func (l *library) Open(
	context.Context,
	domain.Namespace,
) (func(), error) {
	return func() { l.calls = append(l.calls, "close") }, l.called("open")
}

func (l *library) JoinParent(
	context.Context,
	domain.Namespace,
) error {
	return l.called("join")
}

func (l *library) isWaiting(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return l.waits, l.called("state")
}

func TestJoined(
	t *testing.T,
) {
	extension := domain.Arrow{Namespace: mapsRow, Extends: &domain.Extends{Arrow: "github.com/acme/server", Type: "map"}}
	row, unread := domainRuntime.RunOrder{Namespace: mapsRow}, domainRuntime.RunOrder{Namespace: mapsRow, Manifest: &extension}
	ordinary := domainRuntime.RunOrder{Namespace: mapsRow, Manifest: &domain.Arrow{Namespace: mapsRow}}
	testCases := []struct {
		name    string
		library library
		order   domainRuntime.RunOrder
		want    domainRuntime.RunOrder
		calls   []string
	}{
		{"an extension with a row", library{row: extension, waits: true}, row, row, []string{"state", "read", "open", "state", "join", "close"}},
		{"one without a row", library{waits: true}, unread, row, []string{"state", "add", "open", "state", "join", "close"}},
		{"an ordinary arrow", library{waits: true}, ordinary, ordinary, []string{"state"}},
		{"one that is there already", library{row: extension}, row, row, []string{"state"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := &tc.library

			got, err := joining.New(l, l, l, l.isWaiting).Joined(t.Context(), declared, tc.order)

			assert.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.calls, l.calls)
		})
	}
}

func TestJoined_WhatFailsIsAnError(
	t *testing.T,
) {
	extension := &domain.Arrow{Extends: &domain.Extends{Arrow: "github.com/acme/server", Type: "map"}}
	testCases := []struct {
		failing string
		order   domainRuntime.RunOrder
	}{
		{"state", domainRuntime.RunOrder{Namespace: mapsRow}},
		{"read", domainRuntime.RunOrder{Namespace: mapsRow}},
		{"add", domainRuntime.RunOrder{Namespace: mapsRow, Manifest: extension}},
		{"open", domainRuntime.RunOrder{Namespace: mapsRow}},
		{"join", domainRuntime.RunOrder{Namespace: mapsRow}},
	}
	for _, tc := range testCases {
		t.Run(tc.failing, func(t *testing.T) {
			l := &library{row: *extension, waits: true, failing: tc.failing}

			_, err := joining.New(l, l, l, l.isWaiting).Joined(t.Context(), declared, tc.order)

			assert.ErrorIs(t, err, assert.AnError)
		})
	}
}

package sighting_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/sighting"
)

type listing struct {
	runtime.Runtime
	running []runtime.Entry
	err     error
}

func (l listing) Running(
	_ context.Context,
) ([]runtime.Entry, error) {
	return l.running, l.err
}

func TestUseIn_WhoeverRunsFromTheFolder(
	t *testing.T,
) {
	folder := filepath.Dir(program(t, "tool"))
	aside := filepath.Join(folder, ".Tool.quiver-old")
	inside, elsewhere := runtime.Entry{Path: filepath.Join(aside, "tool")}, runtime.Entry{Path: filepath.Join(folder, "tool")}
	tests := map[string]struct {
		list listing
		want bool
	}{
		"one runs from it":       {list: listing{running: []runtime.Entry{elsewhere, inside}}, want: true},
		"one runs beside it":     {list: listing{running: []runtime.Entry{elsewhere}}},
		"nobody can tell":        {list: listing{err: assert.AnError}, want: true},
		"nobody runs any longer": {},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, sighting.UseIn(tc.list)(t.Context(), aside))
		})
	}
}

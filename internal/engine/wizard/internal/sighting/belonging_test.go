package sighting_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/sighting"
)

func TestBelongs_ItsFolderOrAnyOfItsPrograms(
	t *testing.T,
) {
	folder := t.TempDir()
	own := []string{filepath.Join(folder, "arrow"), filepath.Join(folder, "app")}
	inside, shell := runtime.Entry{Path: filepath.Join(own[1], "server")}, runtime.Entry{Path: filepath.Join(folder, "sh")}
	tests := map[string]struct {
		programs []runtime.Entry
		folder   string
		want     bool
	}{
		"it works in the arrow's folder": {[]runtime.Entry{shell}, own[0], true},
		"it works below it":              {nil, filepath.Join(own[0], "bin"), true},
		"it started the arrow's program": {[]runtime.Entry{shell, inside}, "", true},
		"a folder of a similar name":     {[]runtime.Entry{shell}, own[0] + "s", false},
		"nothing is known":               {[]runtime.Entry{{}}, "", false},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, sighting.Belongs(tc.programs, tc.folder, own))
		})
	}
}

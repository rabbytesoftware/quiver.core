package footprint

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func answering(
	moved []string,
	err error,
) MovedOut {
	return func(
		context.Context,
		string,
	) ([]string, error) {
		return moved, err
	}
}

func TestTotal_AddsWhatMovedOut(
	t *testing.T,
) {
	workDir, app, helper := t.TempDir(), t.TempDir(), t.TempDir()
	writeFiles(t, workDir, map[string]int{"record": 100})
	writeFiles(t, app, map[string]int{"Contents/program": 5000, "icon": 30})
	writeFiles(t, helper, map[string]int{"program": 7})
	gone := filepath.Join(app, "gone")
	testCases := []struct {
		name     string
		movedOut []MovedOut
		want     size
	}{
		{name: "nobody to ask", want: size{bytes: 100, files: 1}},
		{name: "nothing moved", movedOut: []MovedOut{answering(nil, nil)}, want: size{bytes: 100, files: 1}},
		{name: "an app", movedOut: []MovedOut{answering([]string{app}, nil)}, want: size{bytes: 5130, files: 3}},
		{name: "two apps", movedOut: []MovedOut{answering([]string{app, helper}, nil)}, want: size{bytes: 5137, files: 4}},
		{name: "an app that went just now", movedOut: []MovedOut{answering([]string{gone, helper}, nil)}, want: size{bytes: 107, files: 2}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			bytes, files, err := Total(context.Background(), workDir, tc.movedOut)

			require.NoError(t, err)
			assert.Equal(t, tc.want, size{bytes: bytes, files: files})
		})
	}
}

func TestTotal_WhenItIsNotKnownWhatMovedOutThereIsNoNumber(
	t *testing.T,
) {
	unknown := errors.New("unknown")

	bytes, files, err := Total(context.Background(), t.TempDir(), []MovedOut{answering(nil, unknown)})

	require.ErrorIs(t, err, unknown)
	assert.Zero(t, bytes)
	assert.Zero(t, files)
}

func TestTotal_EndsWhenTheClientLeavesBeforeTheAppIsCounted(
	t *testing.T,
) {
	left, leave := context.WithCancel(context.Background())
	app := t.TempDir()
	leaving := func(
		context.Context,
		string,
	) ([]string, error) {
		leave()
		return []string{app}, nil
	}

	_, _, err := Total(left, t.TempDir(), []MovedOut{leaving})

	require.ErrorIs(t, err, context.Canceled)
}

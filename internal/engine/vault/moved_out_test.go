package vault

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newUsageVault(
	t *testing.T,
	movedOut MovedOut,
) Vault {
	t.Helper()
	v, err := New(t.TempDir(), t.TempDir(), time.Hour, movedOut)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	fillWorkDir(t, v, movedFrom, 100)
	return v
}

func TestUsage_CountsWhatTheArrowMovedOut(
	t *testing.T,
) {
	app := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(app, "Contents"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(app, "Contents", "program"), make([]byte, 5000), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(app, "icon"), make([]byte, 30), 0o600))
	gone := filepath.Join(app, "gone")
	testCases := []struct {
		name  string
		moved []string
		bytes int64
		files int
	}{
		{name: "nothing", bytes: 100, files: 1},
		{name: "an app", moved: []string{app}, bytes: 5130, files: 3},
		{name: "an app that went just now", moved: []string{gone}, bytes: 100, files: 1},
		{name: "one that went and one that stands", moved: []string{gone, app}, bytes: 5130, files: 3},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			asked := []string{}
			v := newUsageVault(t, func(
				_ context.Context,
				workDir string,
			) ([]string, error) {
				asked = append(asked, workDir)
				return tc.moved, nil
			})
			folder, err := v.WorkDir(context.Background(), movedFrom)
			require.NoError(t, err)

			got, err := v.Usage(context.Background(), movedFrom)

			require.NoError(t, err)
			assert.Equal(t, tc.bytes, got.Bytes)
			assert.Equal(t, tc.files, got.Files)
			assert.Equal(t, []string{folder}, asked)
		})
	}
}

func TestUsage_WhenItIsNotKnownWhatMovedOutThereIsNoNumber(
	t *testing.T,
) {
	unknown := errors.New("unknown")
	v := newUsageVault(t, func(
		context.Context,
		string,
	) ([]string, error) {
		return nil, unknown
	})

	got, err := v.Usage(context.Background(), movedFrom)

	require.ErrorIs(t, err, unknown)
	assert.Zero(t, got)
}

func TestUsage_EndsWhenTheClientLeavesBeforeTheAppIsCounted(
	t *testing.T,
) {
	ctx, leave := context.WithCancel(context.Background())
	app := t.TempDir()
	v := newUsageVault(t, func(
		context.Context,
		string,
	) ([]string, error) {
		leave()
		return []string{app}, nil
	})

	_, err := v.Usage(ctx, movedFrom)

	require.ErrorIs(t, err, context.Canceled)
}

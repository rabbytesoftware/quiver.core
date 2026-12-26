//go:build integration

package kit

import (
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func PlacedProgram(
	t *testing.T,
	home string,
	name string,
) string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(home, func(
		path string,
		entry fs.DirEntry,
		err error,
	) error {
		if err != nil || entry.IsDir() || entry.Name() != name {
			return err
		}
		found = append(found, path)
		return nil
	}))
	require.Len(t, found, 1)
	return found[0]
}

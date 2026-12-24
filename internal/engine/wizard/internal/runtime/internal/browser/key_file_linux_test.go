//go:build linux

package browser

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReadKeyFile_OnlyTheNamedPart(
	t *testing.T,
) {
	path := write(t, filepath.Join(t.TempDir(), "list"),
		"stray=0", "[One]", "# a remark", "a = 1", "a=2", "words", "[Two]", "a=3", "b=4")

	assert.Equal(t, map[string]string{"a": "1"}, readKeyFile(path, "One"))
	assert.Equal(t, map[string]string{"a": "3", "b": "4"}, readKeyFile(path, "Two"))
	assert.Empty(t, readKeyFile(path+".missing", "One"))
}

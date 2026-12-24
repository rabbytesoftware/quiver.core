package download

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestTally_AddsUpWhatIsHereAndWhatComes(
	t *testing.T,
) {
	whole := aheadFile{held: keptFile(t, "tool")}
	half := aheadFile{held: fileNamed(t.TempDir())}
	require.NoError(t, os.WriteFile(half.held.partial(), []byte("ha"), 0o600))
	counted := newTally([]aheadFile{whole, half})
	assert.Equal(t, downloadjob.Progress{Files: 2, Received: 6}, counted.progress())

	var told downloadjob.Progress
	size, all := int64(4), int64(8)
	counted.reporting(1, func(progress downloadjob.Progress) { told = progress })(3, &size)

	assert.Equal(t, downloadjob.Progress{Files: 2, Received: 7, Total: &all}, told)
}

func TestTally_OfNothing(
	t *testing.T,
) {
	none := int64(0)
	assert.Equal(t, downloadjob.Progress{Total: &none}, newTally(nil).progress())
}

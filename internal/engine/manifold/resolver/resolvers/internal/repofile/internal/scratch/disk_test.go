package scratch

import (
	"os"
	"testing"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDisk_EveryFileSpendsTheSameBudget(
	t *testing.T,
) {
	d := &disk{Filesystem: memfs.New(), budget: &budget{limit: 7, ended: noEnd}}
	ways := []func() (billy.File, error){
		func() (billy.File, error) { return d.Create("a") },
		func() (billy.File, error) { return d.OpenFile("a", os.O_RDWR, 0o600) },
		func() (billy.File, error) { return d.TempFile("", "t") },
	}
	for _, open := range ways {
		opened, err := open()
		require.NoError(t, err)
		_, err = opened.Write([]byte("ab"))
		require.NoError(t, err)
	}
	read, err := d.Open("a")
	require.NoError(t, err)

	_, err = read.Write([]byte("ab"))

	assert.ErrorIs(t, err, ErrFull)
	assert.Len(t, d.opened, 4)
}

func TestDisk_AFileThatIsNotThere(
	t *testing.T,
) {
	d := &disk{Filesystem: memfs.New(), budget: &budget{ended: noEnd}}

	_, err := d.Open("nothing")

	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Empty(t, d.opened)
}

//go:build windows

package process

import (
	"bytes"
	"os/exec"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestStreamsOf_AreOnesThatAreInherited(
	t *testing.T,
) {
	given, err := streamsOf(&exec.Cmd{})
	require.NoError(t, err)
	defer given.close()

	ask := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetHandleInformation")
	require.Len(t, given.handles, 3)
	for _, handle := range given.handles {
		var kept uint32
		asked, _, err := ask.Call(uintptr(handle), uintptr(unsafe.Pointer(&kept)))
		require.NotZero(t, asked, err)
		assert.NotZero(t, kept&windows.HANDLE_FLAG_INHERIT)
	}
}

func TestStreamsOf_NoFile_IsRefused(
	t *testing.T,
) {
	_, err := streamsOf(&exec.Cmd{Stdout: &bytes.Buffer{}})

	assert.ErrorIs(t, err, errNoFile)
}

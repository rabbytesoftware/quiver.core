package trim_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/trim"
)

func printingInto(
	t *testing.T,
	path string,
) *os.File {
	t.Helper()
	program, err := os.OpenFile(path, os.O_WRONLY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = program.Close() })
	_, err = program.Seek(0, io.SeekEnd)
	require.NoError(t, err)
	return program
}

func TestToTail_TheFreedPartTakesNoSpace(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "output.log")
	require.NoError(t, os.WriteFile(path, make([]byte, 8<<20), 0o600))
	program := printingInto(t, path)

	_, _, err := trim.ToTail(path, 0, 2<<20, 1<<20, nil)
	require.NoError(t, err)
	_, err = program.WriteString("next\n")
	require.NoError(t, err)

	assert.Less(t, onDisk(t, path), 2<<20)
}

func onDisk(
	t *testing.T,
	path string,
) int {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	require.NoError(t, err)
	var high uint32
	low, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&high)))
	return int(low)
}

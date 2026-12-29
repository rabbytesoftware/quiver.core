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
)

func TestPunch_AFileSomebodyWritesTo(
	t *testing.T,
) {
	const (
		setSparse   = 0x900C4
		setZeroData = 0x980C8
		all         = 8 << 20
		gone        = 7 << 20
	)
	path := filepath.Join(t.TempDir(), "output.log")
	program, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = program.Close() })
	_, err = program.Write(make([]byte, all))
	require.NoError(t, err)

	cutting, err := os.OpenFile(path, os.O_RDWR, 0)
	require.NoError(t, err)
	var returned uint32
	require.NoError(t, windows.DeviceIoControl(windows.Handle(cutting.Fd()), setSparse, nil, 0, nil, 0, &returned, nil))
	hole := struct{ from, to int64 }{0, gone}
	require.NoError(t, windows.DeviceIoControl(windows.Handle(cutting.Fd()), setZeroData, (*byte)(unsafe.Pointer(&hole)), 16, nil, 0, &returned, nil))
	require.NoError(t, cutting.Close())
	_, err = program.WriteString("next\n")
	require.NoError(t, err)

	reading, err := os.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reading.Close() })
	size, err := reading.Seek(0, io.SeekEnd)
	require.NoError(t, err)
	last := make([]byte, 5)
	_, err = reading.ReadAt(last, size-5)
	require.NoError(t, err)
	name, err := windows.UTF16PtrFromString(path)
	require.NoError(t, err)
	var high uint32
	low, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&high)))
	t.Logf("size %d, on disk %d", size, low)
	assert.Equal(t, int64(all+5), size)
	assert.Equal(t, "next\n", string(last))
	assert.Less(t, int64(low), int64(all-gone+(1<<20)))
}

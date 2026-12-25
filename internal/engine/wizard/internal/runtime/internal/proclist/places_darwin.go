//go:build darwin

package proclist

import (
	"bytes"
	"encoding/binary"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	aboutOneProcess = 2
	itsFolders      = 9
	itsProgram      = 11
	programAnswer   = 4096
	folderAnswer    = 2352
	folderStart     = 152
	folderEnd       = 1176
)

func folderOf(
	pid int,
) string {
	var answer [folderAnswer]byte
	size, _, failed := unix.Syscall6(unix.SYS_PROC_INFO, aboutOneProcess, uintptr(pid), itsFolders, 0,
		uintptr(unsafe.Pointer(&answer[0])), folderAnswer)
	if failed != 0 || size != folderAnswer {
		return ""
	}
	return unix.ByteSliceToString(answer[folderStart:folderEnd])
}

func programOf(
	pid int,
) string {
	var answer [programAnswer]byte
	_, _, failed := unix.Syscall6(unix.SYS_PROC_INFO, aboutOneProcess, uintptr(pid), itsProgram, 0,
		uintptr(unsafe.Pointer(&answer[0])), programAnswer)
	if failed != 0 {
		return ""
	}
	return unix.ByteSliceToString(answer[:])
}

func argumentsOf(
	pid int,
) []string {
	raw, err := unix.SysctlRaw(processString, pid)
	if err != nil {
		return nil
	}
	return argumentsIn(raw)
}

func argumentsIn(
	raw []byte,
) []string {
	if len(raw) < argcSize {
		return nil
	}
	count := int(binary.LittleEndian.Uint32(raw))
	_, rest, _ := bytes.Cut(raw[argcSize:], []byte{0})
	written := bytes.Split(bytes.TrimLeft(rest, "\x00"), []byte{0})

	arguments := make([]string, 0, len(written))
	for _, one := range written[:min(count, len(written))] {
		arguments = append(arguments, string(one))
	}
	return arguments
}

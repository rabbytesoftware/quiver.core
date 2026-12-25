//go:build windows

package proclist

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func folderOf(
	_ int,
) string {
	return ""
}

func argumentsOf(
	pid int,
) []string {
	process, err := open(pid)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(process) }()

	arguments, err := windows.DecomposeCommandLine(lineOf(process))
	if err != nil {
		return nil
	}
	return arguments
}

func lineOf(
	process windows.Handle,
) string {
	var size uint32
	_ = windows.NtQueryInformationProcess(process, windows.ProcessCommandLineInformation, nil, 0, &size)
	line := make([]windows.NTUnicodeString, size/uint32(unsafe.Sizeof(windows.NTUnicodeString{}))+1)
	err := windows.NtQueryInformationProcess(process, windows.ProcessCommandLineInformation, unsafe.Pointer(&line[0]), size, &size)
	if err != nil {
		return ""
	}
	return line[0].String()
}

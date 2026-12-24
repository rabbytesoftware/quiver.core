//go:build windows

package process

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func letRun(
	pid int,
) error {
	threads, err := threadsOf(uint32(pid))
	if err == nil && len(threads) == 0 {
		err = windows.ERROR_NOT_FOUND
	}
	for _, thread := range threads {
		err = errors.Join(err, resume(thread))
	}
	if err != nil {
		return fmt.Errorf("process: let %d run: %w", pid, err)
	}
	return nil
}

func threadsOf(
	pid uint32,
) ([]uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return nil, fmt.Errorf("threads: %w", err)
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	var found []uint32
	row := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err = windows.Thread32First(snapshot, &row); err == nil; err = windows.Thread32Next(snapshot, &row) {
		if row.OwnerProcessID != pid {
			continue
		}
		found = append(found, row.ThreadID)
	}
	return found, nil
}

func resume(
	thread uint32,
) error {
	held, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, thread)
	if err != nil {
		return fmt.Errorf("open thread %d: %w", thread, err)
	}
	defer func() { _ = windows.CloseHandle(held) }()

	if _, err := windows.ResumeThread(held); err != nil {
		return fmt.Errorf("resume thread %d: %w", thread, err)
	}
	return nil
}

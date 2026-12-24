//go:build windows

package job

import (
	"errors"
	"fmt"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	namePrefix = `Local\quiver-program-`
	takeable   = windows.PROCESS_SET_QUOTA | windows.PROCESS_TERMINATE
	listed     = 1024
)

var (
	kernel             = windows.NewLazySystemDLL("kernel32.dll")
	procQuery          = kernel.NewProc("QueryInformationJobObject")
	procSet            = kernel.NewProc("SetInformationJobObject")
	procIsProcessInJob = kernel.NewProc("IsProcessInJob")
)

type Job struct {
	handle windows.Handle
}

type members struct {
	assigned uint32
	count    uint32
	pids     [listed]uintptr
}

func Open(
	first domainRuntime.ProcessID,
) (*Job, error) {
	name, err := windows.UTF16PtrFromString(namePrefix + strconv.Itoa(first.PID) + "-" + first.Birth)
	if err != nil {
		return nil, fmt.Errorf("job: name of %d: %w", first.PID, err)
	}
	handle, err := windows.CreateJobObject(nil, name)
	if err != nil {
		return nil, fmt.Errorf("job: open for %d: %w", first.PID, err)
	}
	return &Job{handle: handle}, nil
}

func (j *Job) Take(
	pid int,
) error {
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	set, _, err := procSet.Call(
		uintptr(j.handle),
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)),
		unsafe.Sizeof(limits),
	)
	if set == 0 {
		return fmt.Errorf("job: limits: %w", err)
	}

	process, err := windows.OpenProcess(takeable, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("job: open %d: %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(process) }()
	if err := windows.AssignProcessToJobObject(j.handle, process); err != nil {
		return fmt.Errorf("job: take %d: %w", pid, err)
	}
	return nil
}

func (j *Job) Members() ([]int, error) {
	found := &members{}
	read, _, err := procQuery.Call(
		uintptr(j.handle),
		windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(found)),
		unsafe.Sizeof(*found),
		0,
	)
	if read == 0 && !errors.Is(err, windows.ERROR_MORE_DATA) {
		return nil, fmt.Errorf("job: members: %w", err)
	}

	pids := make([]int, 0, found.count)
	for _, pid := range found.pids[:min(found.count, listed)] {
		pids = append(pids, int(pid))
	}
	return pids, nil
}

func (j *Job) Has(
	process windows.Handle,
) bool {
	var isMember int32
	asked, _, _ := procIsProcessInJob.Call(uintptr(process), uintptr(j.handle), uintptr(unsafe.Pointer(&isMember)))
	return asked != 0 && isMember != 0
}

func (j *Job) Close() {
	_ = windows.CloseHandle(j.handle)
}

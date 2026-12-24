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

func EndingWithUs() (*Job, error) {
	handle, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("job: %w", err)
	}
	j := &Job{handle: handle}
	if err := j.limit(windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK | windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE); err != nil {
		j.Close()
		return nil, err
	}
	return j, nil
}

func (j *Job) Handle() windows.Handle {
	return j.handle
}

func (j *Job) Take(
	pid int,
) error {
	if err := j.LetOutlive(); err != nil {
		return err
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

func (j *Job) LetOutlive() error {
	return j.limit(windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK)
}

func (j *Job) limit(
	flags uint32,
) error {
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = flags
	set, _, err := procSet.Call(
		uintptr(j.handle),
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)),
		unsafe.Sizeof(limits),
	)
	if set == 0 {
		return fmt.Errorf("job: limits: %w", err)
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

	return found.numbers(), nil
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

//go:build windows

package process

import (
	"errors"
	"sync"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type watchedList struct {
	proclist.Proclist

	t    *testing.T
	mu   sync.Mutex
	rows map[int]watchedRow
}

func (w *watchedList) Family(
	process domainRuntime.Process,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	w.note()
	defer w.note()
	return w.Proclist.Family(process, known)
}

func (w *watchedList) rowOf(
	pid int,
) watchedRow {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rows[pid]
}

func (w *watchedList) note() {
	w.mu.Lock()
	defer w.mu.Unlock()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if !assert.NoError(w.t, err) {
		return
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	row := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &row); err == nil; err = windows.Process32Next(snapshot, &row) {
		w.rows[int(row.ProcessID)] = watchedRow{name: windows.UTF16ToString(row.ExeFile[:]), parent: int(row.ParentProcessID)}
	}
	assert.True(w.t, errors.Is(err, windows.ERROR_NO_MORE_FILES), "read every process: %v", err)
}

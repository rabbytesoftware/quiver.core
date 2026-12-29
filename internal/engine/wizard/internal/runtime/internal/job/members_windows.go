//go:build windows

package job

const listed = 1024

type members struct {
	assigned uint32
	count    uint32
	pids     [listed]uintptr
}

func (m *members) numbers() []int {
	found := m.pids[:min(m.count, listed)]
	pids := make([]int, 0, len(found))
	for _, pid := range found {
		pids = append(pids, int(pid))
	}
	return pids
}

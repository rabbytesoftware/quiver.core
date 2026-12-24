package mocks

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type Netbridge struct {
	ReserveErr     error
	ExposeErr      error
	ReleaseErr     error
	PortsErr       error
	ReassignErr    error
	StopRenewalErr error
	ShutdownErr    error
	Closed         bool
	HandOut        map[string]int
	Taken          []int
	OnExpose       func(owner string, names []string)

	mu       sync.Mutex
	requests []netbridge.PortRequest
	reserved map[string][]netbridge.ReservedPort
	released []string
	calls    []string
}

func (m *Netbridge) Reserve(
	_ context.Context,
	owner string,
	requests []netbridge.PortRequest,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, requests...)
	if m.ReserveErr != nil {
		return m.ReserveErr
	}
	taken := slices.IndexFunc(requests, func(request netbridge.PortRequest) bool {
		return request.Chosen != 0 && slices.Contains(m.Taken, request.Chosen)
	})
	if taken >= 0 {
		return &netbridge.PortTakenError{Name: requests[taken].Name, Number: requests[taken].Chosen}
	}
	for _, request := range requests {
		m.reserve(owner, request)
	}
	return nil
}

func (m *Netbridge) reserve(
	owner string,
	request netbridge.PortRequest,
) {
	held := slices.IndexFunc(m.reserved[owner], func(port netbridge.ReservedPort) bool { return port.Name == request.Name })
	if held >= 0 {
		m.reserved[owner][held].Number = cmp.Or(request.Chosen, m.reserved[owner][held].Number)
		return
	}
	if m.reserved == nil {
		m.reserved = make(map[string][]netbridge.ReservedPort)
	}
	m.reserved[owner] = append(m.reserved[owner], netbridge.ReservedPort{
		Name:     request.Name,
		Protocol: request.Protocol,
		Number:   cmp.Or(request.Chosen, m.HandOut[request.Name], request.Preferred),
	})
}

func (m *Netbridge) Expose(
	_ context.Context,
	owner string,
	names []string,
) error {
	m.expose(owner, names)
	if m.OnExpose != nil {
		m.OnExpose(owner, names)
	}
	return m.ExposeErr
}

func (m *Netbridge) expose(
	owner string,
	names []string,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, port := range m.reserved[owner] {
		m.reserved[owner][i].Open = slices.Contains(names, port.Name)
	}
}

func (m *Netbridge) Release(
	_ context.Context,
	owner string,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.released = append(m.released, owner)
	delete(m.reserved, owner)
	return m.ReleaseErr
}

func (m *Netbridge) Ports(
	_ context.Context,
	owner string,
) ([]netbridge.ReservedPort, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.reserved[owner]), m.PortsErr
}

func (m *Netbridge) Reassign(
	_ context.Context,
	from string,
	to string,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ReassignErr != nil {
		return m.ReassignErr
	}
	moved := m.reserved[from]
	delete(m.reserved, from)
	if len(moved) > 0 {
		m.reserved[to] = append(m.reserved[to], moved...)
	}
	return nil
}

func (m *Netbridge) Forwards() bool {
	return !m.Closed
}

func (m *Netbridge) StartRenewal(
	_ context.Context,
) {
	m.record("start renewal")
}

func (m *Netbridge) StopRenewal(
	_ context.Context,
) error {
	m.record("stop renewal")
	return m.StopRenewalErr
}

func (m *Netbridge) Shutdown(
	_ context.Context,
) error {
	m.record("shutdown")
	return m.ShutdownErr
}

func (m *Netbridge) record(
	call string,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, call)
}

func (m *Netbridge) Calls() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

func (m *Netbridge) Requests() []netbridge.PortRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

func (m *Netbridge) Released() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.released)
}

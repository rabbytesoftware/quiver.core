package mocks

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type Netbridge struct {
	ReserveErr  error
	SettleErr   error
	ReleaseErr  error
	ShutdownErr error
	Closed      bool
	HandOut     map[string]string
	Taken       []string
	OnExpose    func(owner string, names []string)

	mu        sync.Mutex
	orders    []netbridge.PortOrder
	previewed []netbridge.PortOrder
	reserved  map[string]map[string]string
	exposed   map[string][]string
	released  []string
	calls     []string
}

func (m *Netbridge) Start(
	_ context.Context,
) {
	m.record("start")
}

func (m *Netbridge) Reserve(
	_ context.Context,
	order netbridge.PortOrder,
) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.orders = append(m.orders, order)
	numbers, err := m.answer(order)
	if err != nil {
		return nil, err
	}
	if m.reserved == nil {
		m.reserved = make(map[string]map[string]string)
	}
	m.reserved[order.Owner] = numbers
	return maps.Clone(numbers), nil
}

func (m *Netbridge) Preview(
	_ context.Context,
	order netbridge.PortOrder,
) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.previewed = append(m.previewed, order)
	return m.answer(order)
}

func (m *Netbridge) answer(
	order netbridge.PortOrder,
) (map[string]string, error) {
	if m.ReserveErr != nil {
		return nil, m.ReserveErr
	}
	numbers := make(map[string]string)
	maps.Copy(numbers, m.reserved[order.Owner])
	for _, port := range order.Declared {
		if order.Chosen[port.Name] == "" && !slices.Contains(order.Needed, port.Name) {
			continue
		}
		number := cmp.Or(order.Chosen[port.Name], numbers[port.Name], m.HandOut[port.Name], order.Stored[port.Name], strconv.Itoa(port.Default))
		if slices.Contains(m.Taken, number) {
			return nil, takenPort(port.Name, number)
		}
		numbers[port.Name] = number
	}
	return numbers, nil
}

func takenPort(
	name string,
	value string,
) error {
	number, err := strconv.Atoi(value)
	if err != nil {
		return err
	}
	return &netbridge.PortTakenError{Name: name, Number: number}
}

func (m *Netbridge) Expose(
	_ context.Context,
	owner string,
	names []string,
) {
	if m.expose(owner, names) && m.OnExpose != nil {
		m.OnExpose(owner, names)
	}
}

func (m *Netbridge) Settle(
	_ context.Context,
	owner string,
) error {
	m.record(fmt.Sprintf("settle %s %v", owner, m.wantedBy(owner)))
	return m.SettleErr
}

func (m *Netbridge) expose(
	owner string,
	names []string,
) (isNew bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.exposed == nil {
		m.exposed = make(map[string][]string)
	}
	before, isKnown := m.exposed[owner]
	m.exposed[owner] = slices.Clone(names)
	return !isKnown || !slices.Equal(before, names)
}

func (m *Netbridge) wantedBy(
	owner string,
) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.exposed[owner]
}

func (m *Netbridge) Open(
	owner string,
) (names []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, name := range m.exposed[owner] {
		if m.reserved[owner][name] != "" {
			names = append(names, name)
		}
	}
	return names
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

func (m *Netbridge) Forwards() bool {
	return !m.Closed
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

func (m *Netbridge) Orders() []netbridge.PortOrder {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.orders)
}

func (m *Netbridge) Previewed() []netbridge.PortOrder {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.previewed)
}

func (m *Netbridge) Released() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.released)
}

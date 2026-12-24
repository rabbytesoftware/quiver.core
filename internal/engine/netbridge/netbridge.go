package netbridge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"sync"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/renewal"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

const (
	maxAllocateAttempts = 64
	stoppingParts       = 4
)

type Netbridge interface {
	Reserve(
		ctx context.Context,
		owner string,
		requests []netbridge.PortRequest,
	) error
	Expose(
		ctx context.Context,
		owner string,
		names []string,
	) error
	Release(
		ctx context.Context,
		owner string,
	) error
	Ports(
		ctx context.Context,
		owner string,
	) ([]netbridge.ReservedPort, error)
	Reassign(
		ctx context.Context,
		from string,
		to string,
	) error
	Forwards() bool
	StartRenewal(
		ctx context.Context,
	)
	StopRenewal(
		ctx context.Context,
	) error
	Shutdown(
		ctx context.Context,
	) error
}

type netbridgeService struct {
	ax            asynx.Asynx[ports.PortAllocation]
	readModel     store.PortStore
	router        router.Router
	renewal       renewal.Renewal
	forwards      bool
	ownsReadModel bool
	portStart     int
	portEnd       int
	reserving     sync.Mutex
	exposing      sync.Mutex
}

func (n *netbridgeService) Reserve(
	ctx context.Context,
	owner string,
	requests []netbridge.PortRequest,
) error {
	n.reserving.Lock()
	defer n.reserving.Unlock()
	var failed []error
	for _, request := range requests {
		failed = append(failed, n.reserve(ctx, owner, request))
	}
	return errors.Join(failed...)
}

func (n *netbridgeService) reserve(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
) error {
	held, err := n.readModel.FindByName(ctx, owner, request.Name)
	if err != nil {
		return fmt.Errorf("reserve %s: %w", request.Name, err)
	}
	if held == nil {
		return n.nameOrAllocate(ctx, owner, request)
	}
	if held.Open || held.Protocol == request.Protocol {
		return nil
	}
	err = n.record(ctx, commands.DeallocatePort{Port: held.Port})
	if err != nil {
		return fmt.Errorf("reserve %s for another protocol: %w", request.Name, err)
	}
	request.Preferred = held.Port
	return n.allocate(ctx, owner, request)
}

func (n *netbridgeService) nameOrAllocate(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
) error {
	known, err := n.readModel.FindByPort(ctx, request.Preferred)
	if err != nil {
		return fmt.Errorf("reserve %s: %w", request.Name, err)
	}
	if known == nil || known.OwnerKey != owner || known.Name != "" {
		return n.allocate(ctx, owner, request)
	}
	return n.record(ctx, commands.ReassignPort{Port: known.Port, OwnerKey: owner, Name: request.Name})
}

func (n *netbridgeService) allocate(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
) error {
	port, err := n.search(ctx, request, 1)
	for attempt := 2; err == nil && n.adoptIfClaimed(ctx, port); attempt++ {
		port, err = n.search(ctx, request, attempt)
	}
	if err != nil {
		return fmt.Errorf("reserve %s: %w", request.Name, err)
	}
	return n.record(ctx, commands.AllocatePort{
		Port:     port,
		Protocol: request.Protocol,
		OwnerKey: owner,
		Name:     request.Name,
	})
}

func (n *netbridgeService) search(
	ctx context.Context,
	request netbridge.PortRequest,
	attempt int,
) (int, error) {
	if attempt > maxAllocateAttempts {
		return 0, ErrNoPortAvailable
	}
	return findAvailablePort(ctx, request.Preferred, n.portStart, n.portEnd, request.Protocol, n.readModel)
}

func (n *netbridgeService) adoptIfClaimed(
	ctx context.Context,
	port int,
) bool {
	current, err := n.ax.Get(ctx, strconv.Itoa(port))
	if err != nil || current.Port == 0 {
		return false
	}
	return n.readModel.Save(ctx, current) == nil
}

func (n *netbridgeService) Expose(
	ctx context.Context,
	owner string,
	names []string,
) error {
	n.exposing.Lock()
	defer n.exposing.Unlock()
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return fmt.Errorf("expose the ports of %s: %w", owner, err)
	}
	var failed []error
	for _, port := range held {
		failed = append(failed, n.exposeIfNamed(ctx, port, names))
	}
	return errors.Join(failed...)
}

func (n *netbridgeService) exposeIfNamed(
	ctx context.Context,
	port ports.PortAllocation,
	names []string,
) error {
	if n.forwards && slices.Contains(names, port.Name) {
		return n.open(ctx, port)
	}
	return n.close(ctx, port)
}

func (n *netbridgeService) open(
	ctx context.Context,
	port ports.PortAllocation,
) error {
	if port.Open && n.router.IsOpen(port.Port) {
		return nil
	}
	if port.Open {
		n.askToOpen(ctx, port)
		return nil
	}
	err := n.record(ctx, commands.OpenPort{Port: port.Port})
	if err != nil {
		return fmt.Errorf("open port %d: %w", port.Port, err)
	}
	n.askToOpen(ctx, port)
	return nil
}

func (n *netbridgeService) close(
	ctx context.Context,
	port ports.PortAllocation,
) error {
	if !port.Open {
		return nil
	}
	n.askToClose(ctx, port)
	err := n.record(ctx, commands.ClosePort{Port: port.Port})
	if err != nil {
		return fmt.Errorf("close port %d: %w", port.Port, err)
	}
	return nil
}

func (n *netbridgeService) askToOpen(
	ctx context.Context,
	port ports.PortAllocation,
) {
	err := n.router.Open(ctx, port.Port, port.Protocol)
	if err != nil {
		slog.WarnContext(ctx, "netbridge: port not opened", "port", port.Port, "owner", port.OwnerKey, "err", err)
	}
}

func (n *netbridgeService) askToClose(
	ctx context.Context,
	port ports.PortAllocation,
) {
	if !n.forwards {
		return
	}
	err := n.router.Close(ctx, port.Port, port.Protocol)
	if err != nil {
		slog.WarnContext(ctx, "netbridge: port not closed", "port", port.Port, "owner", port.OwnerKey, "err", err)
	}
}

func (n *netbridgeService) Release(
	ctx context.Context,
	owner string,
) error {
	n.exposing.Lock()
	defer n.exposing.Unlock()
	n.reserving.Lock()
	defer n.reserving.Unlock()
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return fmt.Errorf("release the ports of %s: %w", owner, err)
	}
	var failed []error
	for _, port := range held {
		failed = append(failed, n.release(ctx, port))
	}
	return errors.Join(failed...)
}

func (n *netbridgeService) release(
	ctx context.Context,
	port ports.PortAllocation,
) error {
	if port.Open {
		n.askToClose(ctx, port)
	}
	err := n.record(ctx, commands.DeallocatePort{Port: port.Port})
	if err != nil {
		return fmt.Errorf("release port %d: %w", port.Port, err)
	}
	return nil
}

func (n *netbridgeService) Ports(
	ctx context.Context,
	owner string,
) ([]netbridge.ReservedPort, error) {
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("ports of %s: %w", owner, err)
	}
	reserved := make([]netbridge.ReservedPort, len(held))
	for i, port := range held {
		reserved[i] = n.describe(port)
	}
	slices.SortFunc(reserved, func(a, b netbridge.ReservedPort) int {
		return cmp.Compare(a.Number, b.Number)
	})
	return reserved, nil
}

func (n *netbridgeService) describe(
	port ports.PortAllocation,
) netbridge.ReservedPort {
	return netbridge.ReservedPort{
		Name:     port.Name,
		Protocol: port.Protocol,
		Number:   port.Port,
		Open:     port.Open && n.router.IsOpen(port.Port),
	}
}

func (n *netbridgeService) Reassign(
	ctx context.Context,
	from string,
	to string,
) error {
	n.exposing.Lock()
	defer n.exposing.Unlock()
	n.reserving.Lock()
	defer n.reserving.Unlock()
	held, err := n.readModel.FindByOwner(ctx, from)
	if err != nil {
		return fmt.Errorf("reassign the ports of %s: %w", from, err)
	}
	var failed []error
	for _, port := range held {
		failed = append(failed, n.record(ctx, commands.ReassignPort{Port: port.Port, OwnerKey: to, Name: port.Name}))
	}
	return errors.Join(failed...)
}

func (n *netbridgeService) Forwards() bool {
	return n.forwards
}

func (n *netbridgeService) StartRenewal(
	ctx context.Context,
) {
	if !n.forwards {
		return
	}
	n.renewal.Start(ctx)
}

func (n *netbridgeService) StopRenewal(
	ctx context.Context,
) error {
	return n.renewal.Stop(ctx)
}

func (n *netbridgeService) renewAll(
	ctx context.Context,
) {
	all, err := n.readModel.FindAll(ctx)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		slog.WarnContext(ctx, "netbridge: open ports not renewed", "err", err)
		return
	}
	for _, port := range all {
		if ctx.Err() != nil {
			return
		}
		n.renew(ctx, port.Port)
	}
}

func (n *netbridgeService) renew(
	ctx context.Context,
	number int,
) {
	n.exposing.Lock()
	defer n.exposing.Unlock()
	port, err := n.readModel.FindByPort(ctx, number)
	if err != nil || port == nil || !port.Open {
		return
	}
	n.askToOpen(ctx, *port)
}

func (n *netbridgeService) Shutdown(
	ctx context.Context,
) error {
	err := errors.Join(n.stopRenewalInPart(ctx), n.ax.Shutdown(ctx), n.stopAskingInPart(ctx))
	if !n.ownsReadModel {
		return err
	}
	return errors.Join(err, n.readModel.Close())
}

func (n *netbridgeService) stopRenewalInPart(
	ctx context.Context,
) error {
	part, release := shutdown.Share(ctx, stoppingParts)
	defer release()
	return n.renewal.Stop(part)
}

func (n *netbridgeService) stopAskingInPart(
	ctx context.Context,
) error {
	part, release := shutdown.Share(ctx, stoppingParts)
	defer release()
	return n.router.Stop(part)
}

func (n *netbridgeService) record(
	ctx context.Context,
	command asynxModels.Command[ports.PortAllocation],
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, err := n.ax.Send(ctx, command)
	if err != nil {
		return err
	}
	n.ax.WaitPublish()
	return nil
}

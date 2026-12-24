package netbridge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/renewal"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

const stoppingParts = 4

type Netbridge interface {
	Reserve(
		ctx context.Context,
		owner string,
		requests []netbridge.PortRequest,
	) error
	CheckNumbers(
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
	ax               asynx.Asynx[ports.PortAllocation]
	readModel        store.PortStore
	router           router.Router
	renewal          renewal.Renewal
	forwards         bool
	ownsReadModel    bool
	portStart        int
	portEnd          int
	recording        sync.Mutex
	wanted           map[int]struct{}
	turns            turn.Turn[int]
	asking           shutdown.Group
	explainPermanent sync.Once
}

func (n *netbridgeService) Release(
	ctx context.Context,
	owner string,
) error {
	n.recording.Lock()
	defer n.recording.Unlock()
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return fmt.Errorf("release the ports of %s: %w", owner, err)
	}
	var failed []error
	for _, port := range held {
		failed = append(failed, n.giveUp(ctx, port))
	}
	return errors.Join(failed...)
}

func (n *netbridgeService) Ports(
	ctx context.Context,
	owner string,
) ([]netbridge.ReservedPort, error) {
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("ports of %s: %w", owner, err)
	}
	held = slices.DeleteFunc(held, func(port ports.PortAllocation) bool { return port.Name == "" })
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
		Open:     n.isWanted(port.Port) && n.router.IsOpen(port.Port),
	}
}

func (n *netbridgeService) Reassign(
	ctx context.Context,
	from string,
	to string,
) error {
	n.recording.Lock()
	defer n.recording.Unlock()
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

func (n *netbridgeService) Shutdown(
	ctx context.Context,
) error {
	err := errors.Join(inPart(ctx, n.renewal.Stop), inPart(ctx, n.asking.Stop), n.ax.Shutdown(ctx))
	if !n.ownsReadModel {
		return err
	}
	return errors.Join(err, n.readModel.Close())
}

func inPart(
	ctx context.Context,
	stop func(ctx context.Context) error,
) error {
	part, release := shutdown.Share(ctx, stoppingParts)
	defer release()
	return stop(part)
}

func (n *netbridgeService) record(
	ctx context.Context,
	command asynxModels.Command[ports.PortAllocation],
) error {
	_, err := n.ax.Send(ctx, command)
	if err != nil {
		return err
	}
	n.ax.WaitPublish()
	return nil
}

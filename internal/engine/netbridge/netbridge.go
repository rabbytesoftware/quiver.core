package netbridge

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/exposure"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/renewal"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

const stoppingParts = 4

type Netbridge interface {
	Start(
		ctx context.Context,
	)
	Reserve(
		ctx context.Context,
		order netbridge.PortOrder,
	) (map[string]string, error)
	Preview(
		ctx context.Context,
		order netbridge.PortOrder,
	) (map[string]string, error)
	Expose(
		ctx context.Context,
		owner string,
		names []string,
	)
	Settle(
		ctx context.Context,
		owner string,
		names []string,
	) error
	Release(
		ctx context.Context,
		owner string,
	) error
	Forwards() bool
	Shutdown(
		ctx context.Context,
	) error
}

type netbridgeService struct {
	ax               asynx.Asynx[ports.PortAllocation]
	readModel        store.PortStore
	router           router.Router
	renewal          renewal.Renewal
	exposure         exposure.Exposure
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
	n.exposure.Forget(owner)
	return errors.Join(failed...)
}

func (n *netbridgeService) Expose(
	ctx context.Context,
	owner string,
	names []string,
) {
	n.exposure.Expose(ctx, owner, names)
}

func (n *netbridgeService) Settle(
	ctx context.Context,
	owner string,
	names []string,
) error {
	return n.exposure.Settle(ctx, owner, names)
}

func (n *netbridgeService) Forwards() bool {
	return n.forwards
}

func (n *netbridgeService) Start(
	ctx context.Context,
) {
	if !n.forwards {
		return
	}
	n.renewal.Start(context.WithoutCancel(ctx))
}

func (n *netbridgeService) Shutdown(
	ctx context.Context,
) error {
	err := errors.Join(inPart(ctx, n.renewal.Stop), n.exposure.Stop(ctx), inPart(ctx, n.asking.Stop), n.ax.Shutdown(ctx))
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

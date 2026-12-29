package netbridge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

func (n *netbridgeService) openExactly(
	ctx context.Context,
	owner string,
	names []string,
) error {
	err := n.want(ctx, owner, names)
	if err != nil {
		return fmt.Errorf("expose the ports of %s: %w", owner, err)
	}
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return fmt.Errorf("expose the ports of %s: %w", owner, err)
	}
	open := slices.DeleteFunc(held, isClosed)
	unneeded := slices.DeleteFunc(slices.Clone(open), func(port ports.PortAllocation) bool { return n.isWanted(port.Port) })
	needed := slices.DeleteFunc(open, func(port ports.PortAllocation) bool { return slices.Contains(unneeded, port) })
	return errors.Join(n.settleAtOnce(ctx, unneeded), n.settleInOrder(ctx, needed))
}

func (n *netbridgeService) settleAtOnce(
	ctx context.Context,
	unneeded []ports.PortAllocation,
) error {
	asked := make([]<-chan error, len(unneeded))
	for i, port := range unneeded {
		asked[i] = n.settle(ctx, port)
	}
	failed := make([]error, len(asked))
	for i, settled := range asked {
		failed[i] = answerOf(ctx, settled)
	}
	return errors.Join(failed...)
}

func (n *netbridgeService) settleInOrder(
	ctx context.Context,
	needed []ports.PortAllocation,
) error {
	failed := make([]error, len(needed))
	for i, port := range needed {
		failed[i] = answerOf(ctx, n.settle(ctx, port))
	}
	return errors.Join(failed...)
}

func isClosed(
	port ports.PortAllocation,
) bool {
	return !port.Open
}

func (n *netbridgeService) want(
	ctx context.Context,
	owner string,
	names []string,
) error {
	n.recording.Lock()
	defer n.recording.Unlock()
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return err
	}
	var failed []error
	for _, port := range held {
		delete(n.wanted, port.Port)
		if !n.forwards || !slices.Contains(names, port.Name) {
			continue
		}
		failed = append(failed, n.wantOpen(ctx, port))
	}
	return errors.Join(failed...)
}

func (n *netbridgeService) wantOpen(
	ctx context.Context,
	port ports.PortAllocation,
) error {
	if !port.Open {
		n.router.Clear(port.Port)
		err := n.record(ctx, commands.OpenPort{Port: port.Port})
		if err != nil {
			return fmt.Errorf("open port %d: %w", port.Port, err)
		}
	}
	n.wanted[port.Port] = struct{}{}
	return nil
}

func (n *netbridgeService) isWanted(
	number int,
) bool {
	n.recording.Lock()
	defer n.recording.Unlock()
	return n.needs(number)
}

func (n *netbridgeService) settle(
	ctx context.Context,
	port ports.PortAllocation,
) <-chan error {
	settled := make(chan error, 1)
	started := n.asking.Go(ctx, func(ctx context.Context) { settled <- n.settleInTurn(ctx, port.Port) })
	if !started {
		settled <- ErrStopped
	}
	return settled
}

func answerOf(
	ctx context.Context,
	settled <-chan error,
) error {
	select {
	case err := <-settled:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (n *netbridgeService) settleLater(
	ctx context.Context,
	port ports.PortAllocation,
) {
	n.asking.Go(context.WithoutCancel(ctx), func(ctx context.Context) {
		logUnsettled(ctx, port, n.settleInTurn(ctx, port.Port))
	})
}

func (n *netbridgeService) settleInTurn(
	ctx context.Context,
	number int,
) error {
	done, err := n.turns.Take(ctx, number)
	if err != nil {
		return err
	}
	defer done()
	port, err := n.readModel.FindByPort(ctx, number)
	if err != nil {
		return fmt.Errorf("settle port %d: %w", number, err)
	}
	if port == nil || !port.Open {
		return nil
	}
	if n.isWanted(number) {
		n.askToOpen(ctx, *port)
		return nil
	}
	return n.close(ctx, *port)
}

func (n *netbridgeService) askToOpen(
	ctx context.Context,
	port ports.PortAllocation,
) {
	if n.router.IsOpen(port.Port) && !n.router.IsDue(port.Port) {
		return
	}
	err := n.router.Open(ctx, port.Port, port.Protocol)
	if errors.Is(err, strategies.ErrOnlyPermanent) {
		n.explainOnce(ctx, err)
		return
	}
	if err != nil {
		slog.WarnContext(ctx, "netbridge: port not opened", "port", port.Port, "owner", port.OwnerKey, "err", err)
	}
}

func (n *netbridgeService) explainOnce(
	ctx context.Context,
	onlyPermanent error,
) {
	n.explainPermanent.Do(func() {
		slog.WarnContext(ctx, "netbridge: ports stay closed on this router", "err", onlyPermanent)
	})
}

func (n *netbridgeService) close(
	ctx context.Context,
	port ports.PortAllocation,
) error {
	err := n.askToClose(ctx, port)
	if err != nil {
		slog.Log(ctx, levelOf(err), "netbridge: port not closed yet", "port", port.Port, "owner", port.OwnerKey, "err", err)
		return ctx.Err()
	}
	return n.recordClosed(ctx, port.Port)
}

func levelOf(
	notClosed error,
) slog.Level {
	if errors.Is(notClosed, router.ErrRefusedAgain) {
		return slog.LevelDebug
	}
	return slog.LevelWarn
}

func (n *netbridgeService) askToClose(
	ctx context.Context,
	port ports.PortAllocation,
) error {
	if !n.forwards || !n.router.MayBeOpen(port.Port) {
		return nil
	}
	return n.router.Close(ctx, port.Port, port.Protocol)
}

func (n *netbridgeService) recordClosed(
	ctx context.Context,
	number int,
) error {
	n.recording.Lock()
	defer n.recording.Unlock()
	port, err := n.readModel.FindByPort(ctx, number)
	if err != nil {
		return fmt.Errorf("close port %d: %w", number, err)
	}
	if port == nil || n.needs(number) {
		return nil
	}
	err = n.record(ctx, closing(*port))
	if err != nil {
		return fmt.Errorf("close port %d: %w", number, err)
	}
	return nil
}

func closing(
	port ports.PortAllocation,
) asynxModels.Command[ports.PortAllocation] {
	if port.Name == "" {
		return commands.DeallocatePort{Port: port.Port}
	}
	return commands.ClosePort{Port: port.Port}
}

func (n *netbridgeService) renewAll(
	ctx context.Context,
) {
	all, err := n.readModel.FindAll(ctx)
	if err != nil {
		slog.WarnContext(ctx, "netbridge: open ports not renewed", "err", err)
		return
	}
	for _, port := range all {
		n.renewIfDue(ctx, port)
	}
}

func (n *netbridgeService) renewIfDue(
	ctx context.Context,
	port ports.PortAllocation,
) {
	if isClosed(port) || !n.router.IsDue(port.Port) {
		return
	}
	logUnsettled(ctx, port, answerOf(ctx, n.settle(ctx, port)))
}

func logUnsettled(
	ctx context.Context,
	port ports.PortAllocation,
	err error,
) {
	if err == nil || ctx.Err() != nil {
		return
	}
	slog.WarnContext(ctx, "netbridge: port not settled", "port", port.Port, "owner", port.OwnerKey, "err", err)
}

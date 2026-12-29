package netbridge

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

var (
	IsListenedOn = isListenedOn
	MayListen    = mayListen
	IsTaken      = isTaken
	IsAnswered   = isAnswered
)

func HeldAs(
	ctx context.Context,
	bridge Netbridge,
	number int,
) (protocol netbridge.Protocol, isOpen bool) {
	n := bridge.(*netbridgeService)
	held, err := n.readModel.FindByPort(ctx, number)
	if err != nil || held == nil {
		return "", false
	}
	return held.Protocol, n.isWanted(number) && n.router.IsOpen(number)
}

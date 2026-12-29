package resolvers

import (
	"fmt"
	"net/url"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
)

func StillAsked(
	waits *throttle.Waits,
	address string,
	now time.Time,
) error {
	if left := waits.Left(hostOf(address), now); left > 0 {
		return fmt.Errorf("%w: %s", &HostBusyError{RetryAfter: left}, address)
	}
	return nil
}

func hostOf(
	address string,
) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return address
	}
	return parsed.Host
}

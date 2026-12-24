package daemon

import (
	"errors"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

type stillStarting struct {
	say func(
		line string,
	)
	from   time.Time
	isSaid bool
}

func (s *stillStarting) hear(
	answer error,
) {
	starting, isStarting := errors.AsType[*client.StartingError](answer)
	isDue := s.say != nil && !s.isSaid && !time.Now().Before(s.from)
	if !isStarting || !isDue {
		return
	}
	s.isSaid = true
	s.say("Core is still starting: " + starting.Reason)
}

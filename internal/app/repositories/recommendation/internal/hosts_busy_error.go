package recommendationinternal

import (
	"fmt"
	"time"
)

type HostsBusyError struct {
	RetryAfter time.Duration
}

func (e *HostsBusyError) Error() string {
	return fmt.Sprintf("recommendation: a host asks to wait %s", e.RetryAfter)
}

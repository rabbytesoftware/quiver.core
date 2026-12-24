package selfupdate

import (
	"os"
	"time"
)

type Daemon interface {
	PID() int
	End(
		patience time.Duration,
	)
}

type daemon struct {
	process *os.Process
}

func (d daemon) PID() int {
	return d.process.Pid
}

func (d daemon) End(
	patience time.Duration,
) {
	_ = d.process.Kill()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, _ = d.process.Wait()
	}()
	select {
	case <-ended:
	case <-time.After(patience):
	}
}

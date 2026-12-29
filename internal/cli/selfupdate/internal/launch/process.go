package launch

import (
	"os"
	"time"
)

type process struct {
	*os.Process
}

func (p process) PID() int {
	return p.Pid
}

func (p process) End(
	patience time.Duration,
) {
	_ = p.Kill()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, _ = p.Wait()
	}()
	select {
	case <-ended:
	case <-time.After(patience):
	}
}

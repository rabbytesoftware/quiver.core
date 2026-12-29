package launch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

type Process interface {
	PID() int
	End(
		patience time.Duration,
	)
	Release() error
}

type process struct {
	*os.Process
}

func Start(
	exe string,
	args []string,
	environ []string,
	attempts []*syscall.SysProcAttr,
) (Process, error) {
	var errs []error
	for _, attrs := range attempts {
		started, err := startWith(exe, args, environ, attrs)
		if err == nil {
			return process{Process: started}, nil
		}
		errs = append(errs, err)
	}
	return nil, fmt.Errorf("selfupdate: start %s: %w", exe, errors.Join(errs...))
}

func startWith(
	exe string,
	args []string,
	environ []string,
	attrs *syscall.SysProcAttr,
) (*os.Process, error) {
	cmd := exec.Command(exe, args...)
	cmd.Env, cmd.SysProcAttr = environ, attrs
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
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

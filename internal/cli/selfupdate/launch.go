package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/rabbytesoftware/quiver.core/internal/core/starter"
)

func Detach(
	exe string,
	args ...string,
) error {
	started, err := launch(exe, args, os.Environ(), detachAttempts())
	if err != nil {
		return err
	}
	return started.Release()
}

func startDetached(
	exe string,
	args []string,
	startedBy string,
) (Daemon, error) {
	started, err := launch(exe, args, starter.Environ(startedBy), detachAttempts())
	if err != nil {
		return nil, err
	}
	return daemon{process: started}, nil
}

func launch(
	exe string,
	args []string,
	environ []string,
	attempts []*syscall.SysProcAttr,
) (*os.Process, error) {
	var errs []error
	for _, attrs := range attempts {
		started, err := launchWith(exe, args, environ, attrs)
		if err == nil {
			return started, nil
		}
		errs = append(errs, err)
	}
	return nil, fmt.Errorf("selfupdate: start %s: %w", exe, errors.Join(errs...))
}

func launchWith(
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

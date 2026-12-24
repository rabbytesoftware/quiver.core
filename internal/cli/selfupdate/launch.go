package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func Detach(
	exe string,
	args ...string,
) error {
	started, err := launch(exe, args, detachAttempts())
	if err != nil {
		return err
	}
	return started.Release()
}

func startDetached(
	exe string,
	args []string,
) (Daemon, error) {
	started, err := launch(exe, args, detachAttempts())
	if err != nil {
		return nil, err
	}
	return daemon{process: started}, nil
}

func launch(
	exe string,
	args []string,
	attempts []*syscall.SysProcAttr,
) (*os.Process, error) {
	var errs []error
	for _, attrs := range attempts {
		cmd := exec.Command(exe, args...) // #nosec G204 G702 -- this binary's own path, or the daemon's own recorded command line
		cmd.SysProcAttr = attrs
		if err := cmd.Start(); err != nil {
			errs = append(errs, err)
			continue
		}
		return cmd.Process, nil
	}
	return nil, fmt.Errorf("selfupdate: start %s: %w", exe, errors.Join(errs...))
}

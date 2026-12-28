package selfupdate

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
)

// Detach starts the update as a process of its own, with no stdio so the
// caller's run step sees both pipes close and ends, and returns at once.
func Detach(
	exe string,
	args ...string,
) error {
	_, err := launch(exe, args, detachAttempts())
	return err
}

func startDetached(
	exe string,
	args []string,
) (int, error) {
	return launch(exe, args, detachAttempts())
}

// launch starts exe with the first attributes that let it start: a detach
// that asks for more (leaving a job on Windows) may be refused where a plainer
// one is not.
func launch(
	exe string,
	args []string,
	attempts []*syscall.SysProcAttr,
) (int, error) {
	var errs []error
	for _, attrs := range attempts {
		cmd := exec.Command(exe, args...) // #nosec G204 G702 -- this binary's own path, or the daemon's own recorded command line
		cmd.SysProcAttr = attrs
		if err := cmd.Start(); err != nil {
			errs = append(errs, err)
			continue
		}
		pid := cmd.Process.Pid
		return pid, cmd.Process.Release()
	}
	return 0, fmt.Errorf("selfupdate: start %s: %w", exe, errors.Join(errs...))
}

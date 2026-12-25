package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/charmbracelet/x/term"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands"
	"github.com/rabbytesoftware/quiver.core/internal/cli/daemon"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

const clearLine = "\r\033[K"

func newCLIDeps() commands.Deps {
	return commands.Deps{
		Version: version,
		IsTTY:   stdoutIsTTY,
		EnsureDaemon: func(
			ctx context.Context,
		) error {
			mgr, err := daemon.NewManager()
			if err != nil {
				return err
			}
			mgr.Say = sayTo(os.Stderr, lineStartOf(os.Stderr))
			return mgr.Ensure(ctx)
		},
	}
}

func sayTo(
	stderr io.Writer,
	lineStart string,
) func(
	line string,
) {
	return func(
		line string,
	) {
		_, _ = fmt.Fprintln(stderr, lineStart+"quiver:", line)
	}
}

func lineStartOf(
	stderr *os.File,
) string {
	if !fileIsTTY(stderr) {
		return ""
	}
	return clearLine
}

func stdoutIsTTY() bool {
	return fileIsTTY(os.Stdout)
}

// fileIsTTY asks the terminal itself: a character device such as /dev/null
// is no terminal, and handing it to the interactive renderer fails the
// command.
func fileIsTTY(f *os.File) bool {
	return term.IsTerminal(f.Fd())
}

// shouldManageDaemon reports whether the invocation may stop an idle local
// daemon afterwards. Running the daemon itself is exempt, and so is
// self-update, which replaces the daemon: the pid file it would signal names
// the one that was just stopped.
func shouldManageDaemon(args []string) bool {
	for _, arg := range args {
		if arg == "daemon" || arg == "self-update" {
			return false
		}
		if len(arg) > 0 && arg[0] != '-' {
			return true
		}
	}
	return true
}

func tidyDaemon(
	ctx context.Context,
	stderr io.Writer,
) {
	mgr, err := daemon.NewManager()
	if err != nil {
		return
	}
	if err := stopIdleDaemon(ctx, mgr); err != nil {
		_, _ = fmt.Fprintln(stderr, "quiver:", err)
	}
}

func stopIdleDaemon(
	ctx context.Context,
	mgr *daemon.Manager,
) error {
	if !mgr.HasStarted() {
		return nil
	}
	core, err := client.New(gateway.LocalURI(mgr.Socket))
	if err != nil {
		return err
	}
	runtimes, err := core.ListRuntimes(ctx)
	if _, isSilent := errors.AsType[*client.ConnError](err); isSilent {
		return mgr.ForgetUnlessHeld()
	}
	if err != nil || slices.ContainsFunc(runtimes, isActive) {
		return nil
	}
	return mgr.Stop(ctx)
}

func isActive(
	runtime dto.ArrowRuntimeDTO,
) bool {
	return commands.IsActiveState(runtime.State) || runtime.Settling
}

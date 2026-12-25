package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/rabbytesoftware/quiver.core/internal"
	"github.com/rabbytesoftware/quiver.core/internal/core/starter"
)

func newDaemonCmd() *cobra.Command {
	var host string

	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Start the Quiver API server",
		RunE: func(
			_ *cobra.Command,
			_ []string,
		) error {
			return runDaemon(host)
		},
	}

	cmd.Flags().StringVar(&host, "host", "", `host URI to bind (overrides config). Examples:
  unix:///custom/path/quiver.sock   Unix domain socket at custom path
  unix://                           Unix domain socket at default path (~/.quiver/quiver.sock; the named pipe on Windows)
  npipe://quiver                    Windows named pipe (\\.\pipe\quiver)
  tcp://0.0.0.0:40257               TCP socket (remote mode)`)

	return cmd
}

func runDaemon(
	host string,
) error {
	startedBy, notTaken := starter.Take()
	if err := scopeDevHome(version); err != nil {
		return err
	}

	defer surviveBrokenLogPipe()()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listener, scheme, err := internal.PrepareGateway(host)
	if err != nil {
		return err
	}

	container, err := internal.New(
		ctx, version, buildID,
		internal.WithCommit(commit),
		internal.WithBuiltAt(builtAt),
		internal.WithChannel(channel),
		internal.WithStop(stop),
		internal.WithStartedBy(startedBy),
		internal.WithGateway(listener, scheme),
		internal.WithRecommendations(),
	)
	if err != nil {
		_ = listener.Close()
		return unlessStopped(ctx, err)
	}

	if notTaken != nil {
		slog.Warn("daemon: who started it is not known", "err", notTaken)
	}
	slog.Info("starting quiver daemon", "version", version, "build", buildID)

	return container.Start(ctx, host)
}

func unlessStopped(
	ctx context.Context,
	err error,
) error {
	isStopped := errors.Is(err, internal.ErrHomeInUse) || errors.Is(err, context.Canceled)
	if ctx.Err() != nil && isStopped {
		return nil
	}
	return err
}

// scopeDevHome points QUIVER_HOME at a .quiver directory inside the current
// working directory when running an unstamped dev build — the default
// whenever the binary wasn't built through make build's -ldflags, i.e.
// `go run ./cmd/quiver daemon`. This keeps a local run's state (events,
// store, vault cache, config.yaml, logs) out of the real ~/.quiver a release
// build uses, so it can never share or corrupt that state. A QUIVER_HOME the
// caller already set is left untouched.
func scopeDevHome(binVersion string) error {
	if binVersion != "dev" {
		return nil
	}
	if _, ok := os.LookupEnv("QUIVER_HOME"); ok {
		return nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("scope dev home: %w", err)
	}

	if err := os.Setenv("QUIVER_HOME", filepath.Join(cwd, ".quiver")); err != nil {
		return fmt.Errorf("scope dev home: %w", err)
	}
	return nil
}

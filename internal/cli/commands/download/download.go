package download

import (
	"github.com/spf13/cobra"

	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/clierr"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runner"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/session"
)

type Commands interface {
	Cmd() *cobra.Command
}

type commands struct {
	sess session.Session
	rb   runner.Builder
}

func New(
	sess session.Session,
	rb runner.Builder,
) Commands {
	return &commands{sess: sess, rb: rb}
}

func (c *commands) Cmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Manage the download queue",
	}
	cmd.AddCommand(clierr.AllowInConsole(
		c.listCmd(), c.pauseCmd(), c.resumeCmd(), c.nowCmd(), c.cancelCmd(),
	)...)
	clierr.AllowInConsole(cmd)
	return cmd
}

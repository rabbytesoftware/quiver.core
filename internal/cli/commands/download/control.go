package download

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/invoke"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
)

const frontPosition = 0

type order func(
	ctx context.Context,
	id string,
) error

func (c *commands) control(
	action output.Action,
	short string,
	orderOf func(cli *client.Client) order,
) *cobra.Command {
	return &cobra.Command{
		Use:   string(action) + " <job>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return c.run(cmd, action, args[0], orderOf)
		},
	}
}

func (c *commands) run(
	cmd *cobra.Command,
	action output.Action,
	id string,
	orderOf func(cli *client.Client) order,
) error {
	return invoke.RunMutation(c.sess, c.rb, cmd, action, id, func(cli *client.Client) error {
		return orderOf(cli)(cmd.Context(), id)
	})
}

func (c *commands) pauseCmd() *cobra.Command {
	return c.control(output.ActionPause, "Pause the download at the front", func(cli *client.Client) order {
		return cli.PauseDownload
	})
}

func (c *commands) resumeCmd() *cobra.Command {
	return c.control(output.ActionResume, "Resume the download at the front", func(cli *client.Client) order {
		return cli.ResumeDownload
	})
}

func (c *commands) nowCmd() *cobra.Command {
	return c.control(output.ActionNow, "Download a job before the others", moveToFront)
}

func moveToFront(
	cli *client.Client,
) order {
	return func(ctx context.Context, id string) error {
		return cli.MoveDownload(ctx, id, frontPosition)
	}
}

func (c *commands) cancelCmd() *cobra.Command {
	return c.control(output.ActionCancel, "Cancel a download", func(cli *client.Client) order {
		return cli.CancelDownload
	})
}

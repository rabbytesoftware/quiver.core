package runtime

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/clierr"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/theme"
)

func (c *commands) watchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "watch <namespace>",
		Short: "Stream live runtime events for an arrow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := clierr.ValidNS(args[0]); err != nil {
				return err
			}

			return c.streamWatch(cmd, args[0])
		},
	}
}

func (c *commands) streamWatch(
	cmd *cobra.Command,
	ns string,
) error {
	r, err := c.rb.Build(cmd, c.sess.IsTTY())
	if err != nil {
		return err
	}

	cli, err := c.sess.Client(cmd.Context(), cmd)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	queues, err := cli.SubscribeDownloads(ctx)
	if err != nil {
		return err
	}

	events, err := cli.SubscribeRuntime(ctx, ns)
	if err != nil {
		return err
	}

	seen := newWatching(ns)
	model := flow.NewStreaming(r.Theme(), flow.StreamOpts[output.Watch]{
		Label: "watching " + ns,
		Start: func() (<-chan flow.Event[output.Watch], error) { return seen.stream(ctx, events, queues), nil },
		View:  viewWatch(ns),
	})

	return r.Run(ctx, model)
}

// viewWatch renders the transitions seen so far, and closes with the reason
// the stream ended so a finished watch does not look like a hung one.
func viewWatch(ns string) func([]component.Step, *output.Watch, theme.Theme) string {
	return func(steps []component.Step, final *output.Watch, t theme.Theme) string {
		if final == nil {
			return component.Steps(steps, t)
		}

		return component.Steps(steps, t) + "\n" + component.Outcome(component.Result{
			OK:      true,
			Subject: "watch " + ns,
			Message: "stream closed",
		}, t)
	}
}

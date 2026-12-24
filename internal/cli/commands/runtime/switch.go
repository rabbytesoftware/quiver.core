package runtime

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/clierr"
)

const (
	switchOp     = "switch"
	switchMethod = "update"
)

func (c *commands) switchCmd() *cobra.Command {
	opts := &methodOpts{}
	cmd := &cobra.Command{
		Use:   switchOp + " <namespace> <version>",
		Short: "Switch an arrow to another version or channel, keeping its data",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return c.switchTo(cmd, args[0], args[1], *opts)
		},
	}
	cmd.Annotations = map[string]string{clierr.AnnotationLifecycle: "true"}
	cmd.Flags().BoolVar(&opts.detach, "detach", false, "start the switch without waiting")
	cmd.Flags().StringArrayVar(&opts.data, "data", nil, "variable of the new version as key=value (repeatable)")
	return cmd
}

func (c *commands) switchTo(
	cmd *cobra.Command,
	ns string,
	selector string,
	opts methodOpts,
) error {
	if err := clierr.ValidNS(ns); err != nil {
		return err
	}
	vars, err := clierr.ParseData(opts.data)
	if err != nil {
		return err
	}
	return c.invoke(cmd, ns, switchOp, switchMethod, opts.detach, func(
		ctx context.Context,
		cli *client.Client,
	) (string, bool, error) {
		return cli.SwitchArrow(ctx, ns, selector, vars)
	})
}

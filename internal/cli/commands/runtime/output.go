package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/clierr"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/invoke"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/theme"
)

var errOutputCut = errors.New("the connection ended before the output did; run it again")

func (c *commands) outputCmd() *cobra.Command {
	var asked outputFlags
	cmd := &cobra.Command{
		Use:   "output <namespace>",
		Short: "Print what the last run of a method printed",
		Args:  cobra.ExactArgs(1),
		RunE: func(
			cmd *cobra.Command,
			args []string,
		) error {
			return c.showOutput(cmd, args[0], asked)
		},
	}
	cmd.Flags().StringVar(&asked.method, "method", "run", "method whose output is printed")
	cmd.Flags().BoolVarP(&asked.follow, "follow", "f", false, "keep printing until the method ends")
	return cmd
}

func (c *commands) showOutput(
	cmd *cobra.Command,
	ns string,
	asked outputFlags,
) error {
	if err := clierr.ValidNS(ns); err != nil {
		return err
	}
	r, err := c.rb.Build(cmd, c.sess.IsTTY())
	if err != nil {
		return err
	}
	method := apiMethod(asked.method)
	if asked.follow {
		return c.followOutput(cmd, ns, method, r.Format())
	}
	return c.readOutput(cmd, ns, method, r.Format())
}

func (c *commands) readOutput(
	cmd *cobra.Command,
	ns string,
	method string,
	format tui.Format,
) error {
	if format == tui.FormatTable {
		return c.printOutput(cmd, ns, method)
	}
	return invoke.RunInstant(c.sess, c.rb, cmd, "", func(
		cli *client.Client,
	) (outputdto.DTO, error) {
		return cli.ReadOutput(cmd.Context(), ns, method)
	}, viewOutput)
}

func viewOutput(
	read outputdto.DTO,
	_ theme.Theme,
) string {
	return read.Text
}

func (c *commands) printOutput(
	cmd *cobra.Command,
	ns string,
	method string,
) error {
	cli, err := c.sess.Client(cmd.Context(), cmd)
	if err != nil {
		return err
	}
	read, err := cli.ReadOutput(cmd.Context(), ns, method)
	if err != nil {
		return err
	}
	_, err = io.WriteString(cmd.OutOrStdout(), read.Text)
	return err
}

func (c *commands) followOutput(
	cmd *cobra.Command,
	ns string,
	method string,
	format tui.Format,
) error {
	write, err := eventWriter(cmd.OutOrStdout(), format)
	if err != nil {
		return err
	}
	cli, err := c.sess.Client(cmd.Context(), cmd)
	if err != nil {
		return err
	}
	ctx, leave := context.WithCancel(cmd.Context())
	defer leave()
	events, err := cli.FollowOutput(ctx, ns, method)
	if err != nil {
		return err
	}

	for event := range events {
		if err := write(event); err != nil {
			return fmt.Errorf("print output: %w", err)
		}
		if event.Event == outputdto.EventEnded {
			return nil
		}
	}
	return errOutputCut
}

func eventWriter(
	w io.Writer,
	format tui.Format,
) (func(event outputdto.EventDTO) error, error) {
	if format == tui.FormatTable {
		return textWriter(w), nil
	}
	if format == tui.FormatJSON {
		return jsonWriter(w), nil
	}
	return nil, tui.Usage("--follow writes text or json")
}

func jsonWriter(
	w io.Writer,
) func(
	event outputdto.EventDTO,
) error {
	encoder := json.NewEncoder(w)
	return func(
		event outputdto.EventDTO,
	) error {
		return encoder.Encode(event)
	}
}

func textWriter(
	w io.Writer,
) func(
	event outputdto.EventDTO,
) error {
	return func(
		event outputdto.EventDTO,
	) error {
		if event.Text == nil {
			return nil
		}
		_, err := io.WriteString(w, *event.Text)
		return err
	}
}

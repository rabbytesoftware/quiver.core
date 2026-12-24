package download

import (
	"strconv"

	"github.com/spf13/cobra"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/invoke"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/theme"
)

const wholePercent = 100

func (c *commands) listCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the queued and the finished downloads",
		Args:  cobra.NoArgs,
		RunE:  c.list,
	}
}

func (c *commands) list(
	cmd *cobra.Command,
	_ []string,
) error {
	return invoke.RunInstant(
		c.sess, c.rb, cmd, "loading downloads",
		func(cli *client.Client) (dto.QueueDTO, error) { return cli.Downloads(cmd.Context()) },
		table,
	)
}

func table(
	queue dto.QueueDTO,
	t theme.Theme,
) string {
	columns := []component.Column{
		{Title: "JOB"}, {Title: "ARROW"}, {Title: "VERB"}, {Title: "STAGE"}, {Title: "DOWNLOADED"},
	}
	rows := make([][]string, 0, len(queue.Jobs))
	for _, job := range queue.Jobs {
		rows = append(rows, []string{job.ID, job.Namespace, job.Verb, stage(job, queue.Paused), downloaded(job)})
	}
	return component.Table(columns, rows, "no downloads", t)
}

func stage(
	job dto.JobDTO,
	paused bool,
) string {
	isFront := job.Position != nil && *job.Position == frontPosition
	if paused && isFront {
		return "paused"
	}
	return job.Stage
}

func downloaded(
	job dto.JobDTO,
) string {
	if job.Total == nil || *job.Total == 0 {
		return ""
	}
	return strconv.FormatInt(job.Received*wholePercent / *job.Total, 10) + "%"
}

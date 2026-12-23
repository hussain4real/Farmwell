package commands

import (
	"cmp"
	"context"
	"strconv"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
)

// OpsFailedJobWatermark prints the latest terminal queue failure ID for monitoring.
type OpsFailedJobWatermark struct{}

func (*OpsFailedJobWatermark) Name() string { return "ops:failed-job-watermark" }
func (*OpsFailedJobWatermark) Description() string {
	return "Print the latest terminal queue failure ID for monitoring"
}

func (*OpsFailedJobWatermark) Run(ctx context.Context, c *console.Console) error {
	failedCfg := config.From(ctx).Queue.Failed
	table := cmp.Or(failedCfg.Table, "failed_jobs")

	queryCtx := ctx
	if failedCfg.Connection != "" {
		queryCtx = db.Connection(ctx, failedCfg.Connection)
	}

	latest, err := db.Table(table).Max[*int64](queryCtx, "id")
	if err != nil {
		return err
	}

	if latest == nil {
		c.Line("0")
		return nil
	}
	c.Line(strconv.FormatInt(*latest, 10))
	return nil
}

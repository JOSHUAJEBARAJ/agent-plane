package agentplane

import (
	"context"

	"go.temporal.io/sdk/client"
)

func CancelTask(
	ctx context.Context,
	c client.Client,
	taskID string,
) error {

	return c.CancelWorkflow(
		ctx,
		taskID,
		"",
	)
}

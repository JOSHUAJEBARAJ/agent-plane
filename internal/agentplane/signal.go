package agentplane

import (
	"context"

	"go.temporal.io/sdk/client"
)

func SendInstruction(
	ctx context.Context,
	c client.Client,
	taskID string,
	instruction string,
) error {

	return c.SignalWorkflow(
		ctx,
		taskID,
		"",
		"user_instruction",
		instruction,
	)
}

func NotifyUploadComplete(
	ctx context.Context,
	c client.Client,
	taskID string,
	uploadedPath string,
) error {
	return c.SignalWorkflow(
		ctx,
		taskID,
		"",
		"upload_complete",
		uploadedPath,
	)
}

package main

import (
	"context"

	"go.temporal.io/sdk/client"
)

func SubmitTask(
	ctx context.Context,
	c client.Client,
	taskID string,
	prompt string,
	requiresUpload bool,
) (string, error) {

	// options
	options := client.StartWorkflowOptions{
		ID:        taskID,
		TaskQueue: "agent-queue",
	}
	workflowRun, err := c.ExecuteWorkflow(
		ctx,
		options,
		AgentWorkflow,
		prompt,
		requiresUpload,
	)

	if err != nil {
		return "", err
	}

	return workflowRun.GetID(), nil

}

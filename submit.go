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
) (string, error) {

	// options
	options := client.StartWorkflowOptions{
		ID:        taskID,
		TaskQueue: "agent-queue",
	}
	run, err := c.ExecuteWorkflow(
		ctx,
		options,
		AgentWorkflow,
		prompt,
	)

	if err != nil {
		return "", err
	}

	return run.GetID(), nil

}

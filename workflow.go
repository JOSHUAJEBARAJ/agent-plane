package main

import (
	"time"

	"go.temporal.io/sdk/workflow"
)

func AgentWorkflow(
	ctx workflow.Context,
	prompt string,
) (string, error) {

	ctx = workflow.WithActivityOptions(
		ctx,
		workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
		},
	)

	var sandboxID string

	err := workflow.ExecuteActivity(
		ctx,
		ProvisionSandboxActivity,
		"agent-temporal-001",
	).Get(ctx, &sandboxID)

	if err != nil {
		return "", err
	}

	// add sleep
	err = workflow.Sleep(ctx, 60*time.Second)
	if err != nil {
		return "", err
	}

	return sandboxID, nil

}

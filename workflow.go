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
	var result CommandResult

	err = workflow.ExecuteActivity(
		ctx,
		ExecuteCommandActivity,
		sandboxID,
		[]string{"hostname"},
	).Get(ctx, &result)

	if err != nil {
		return "", err
	}

	return result.Stdout, nil

}

package main

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func AgentWorkflow(
	ctx workflow.Context,
	prompt string,
) (string, error) {

	ctx = workflow.WithActivityOptions(
		ctx,
		workflow.ActivityOptions{
			StartToCloseTimeout: 10 * time.Second,

			RetryPolicy: &temporal.RetryPolicy{
				InitialInterval:    2 * time.Second,
				BackoffCoefficient: 2.0,
				MaximumInterval:    10 * time.Second,
				MaximumAttempts:    4,
			},
		},
	)
	ctx = workflow.WithActivityOptions(
		ctx,
		workflow.ActivityOptions{
			StartToCloseTimeout: 60 * time.Second,
			RetryPolicy: &temporal.RetryPolicy{
				MaximumAttempts: 3,
			},
		},
	)

	messages := []Message{
		{
			Role:    "user",
			Content: prompt,
		},
	}

	var response Message

	err := workflow.ExecuteActivity(
		ctx,
		CallLLMActivity,
		messages,
		[]Tool{},
	).Get(ctx, &response)

	if err != nil {
		return "", err
	}

	return response.Content, nil

	// var sandboxID string

	// err := workflow.ExecuteActivity(
	// 	ctx,
	// 	ProvisionSandboxActivity,
	// 	"agent-temporal-001",
	// ).Get(ctx, &sandboxID)

	// if err != nil {
	// 	return "", err
	// }
	// var result CommandResult

	// err = workflow.ExecuteActivity(
	// 	ctx,
	// 	ExecuteCommandActivity,
	// 	sandboxID,
	// 	[]string{"hostname"},
	// ).Get(ctx, &result)

	// if err != nil {
	// 	return "", err
	// }

	// return result.Stdout, nil

}

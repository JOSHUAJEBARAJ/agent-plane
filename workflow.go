package main

import (
	"go.temporal.io/sdk/workflow"
)

func AgentWorkflow(
	ctx workflow.Context,
	prompt string,
) (string, error) {

	return "Agent received: " + prompt, nil
}

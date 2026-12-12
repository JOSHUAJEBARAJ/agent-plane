package main

import (
	"context"

	"go.temporal.io/sdk/client"
)

func GetAgentState(
	ctx context.Context,
	c client.Client,
	taskID string,
) (AgentState, error) {

	response, err := c.QueryWorkflow(
		ctx,
		taskID,
		"", // get the latest status
		"agent_state",
	)

	if err != nil {
		return AgentState{}, err
	}

	var state AgentState

	err = response.Get(&state)
	if err != nil {
		return AgentState{}, err
	}

	return state, nil
}

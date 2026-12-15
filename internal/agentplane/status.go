package agentplane

import (
	"context"
	"fmt"
	"time"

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

func WaitForWorkspace(
	ctx context.Context,
	c client.Client,
	taskID string,
) (string, error) {

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		state, err := GetAgentState(ctx, c, taskID)

		if err != nil {
			return "", err
		}

		switch state.Status {

		case StatusWaitingForUpload:
			return state.WorkspaceName, nil

		case StatusFailed, StatusCancelled, StatusCompleted:
			return "", fmt.Errorf(
				"unexpected agent status: %s",
				state.Status,
			)
		}

		select {
		case <-ctx.Done():
			return "", ctx.Err()

		case <-ticker.C:
		}
	}
}

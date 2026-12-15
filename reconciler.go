package main

import (
	"context"
	"log/slog"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
)

func IsWorkflowTerminal(
	ctx context.Context,
	c client.Client,
	request PermitRequest,
) (bool, error) {

	resp, err := c.DescribeWorkflowExecution(
		ctx,
		request.WorkflowID,
		request.RunID,
	)

	if err != nil {
		return false, err
	}

	status := resp.GetWorkflowExecutionInfo().GetStatus()

	switch status {
	case enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED,
		enumspb.WORKFLOW_EXECUTION_STATUS_FAILED,
		enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED,
		enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED,
		enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT,
		enumspb.WORKFLOW_EXECUTION_STATUS_CONTINUED_AS_NEW:

		return true, nil

	default:
		return false, nil
	}
}

func GetSemaphoreState(
	ctx context.Context,
	c client.Client,
) (SemaphoreState, error) {

	var state SemaphoreState

	result, err := c.QueryWorkflow(
		ctx,
		SemaphoreWorkflowID,
		"",
		"semaphore_state",
	)

	if err != nil {
		return state, err
	}

	if err := result.Get(&state); err != nil {
		return state, err
	}

	return state, nil
}

func ReconcilePermits(
	ctx context.Context,
	c client.Client,
) error {

	state, err := GetSemaphoreState(ctx, c)
	if err != nil {
		return err
	}

	for _, request := range state.Holders {

		terminal, err := IsWorkflowTerminal(ctx, c, request)

		if err != nil {
			slog.Warn("Failed to verify workflow status",
				"workflow_id", request.WorkflowID,
				"run_id", request.RunID,
				"error", err,
			)
			continue
		}

		if !terminal {
			continue
		}

		slog.Warn("Orphaned permit detected",
			"workflow_id", request.WorkflowID,
			"run_id", request.RunID,
		)
	}

	return nil
}

package main

import "go.temporal.io/sdk/workflow"

// we want to always talk to the same workflow id
const SemaphoreWorkflowID = "agentplane-semaphore"

type PermitRequest struct {
	WorkflowID string
	RunID      string
}

type SemaphoreState struct {
	Capacity int
	Holders  map[string]PermitRequest
	Queue    []PermitRequest
}

func (r PermitRequest) Key() string {
	return r.WorkflowID + ":" + r.RunID
}

func SemaphoreWorkflow(ctx workflow.Context, capacity int) error {

	state := SemaphoreState{
		Capacity: capacity,
		Holders:  make(map[string]PermitRequest),
		Queue:    []PermitRequest{},
	}

	err := workflow.SetQueryHandler(
		ctx,
		"semaphore_state",
		func() (SemaphoreState, error) {
			return state, nil
		},
	)

	if err != nil {
		return err
	}

	// keeps the workflow alive without continuously consuming CPU.
	return workflow.Await(ctx, func() bool {
		return false
	})
}

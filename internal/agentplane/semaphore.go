package agentplane

import (
	"context"
	"errors"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"
)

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
	Released map[string]bool
}

func (r PermitRequest) Key() string {
	return r.WorkflowID + ":" + r.RunID
}

func SemaphoreWorkflow(ctx workflow.Context, capacity int) error {

	// 1. Initialize semaphore state
	state := SemaphoreState{
		Capacity: capacity,
		Holders:  make(map[string]PermitRequest),
		Queue:    []PermitRequest{},
		Released: make(map[string]bool),
	}

	// 2. Register query handler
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

	// 3. Create signal channels
	acquireChannel := workflow.GetSignalChannel(
		ctx,
		"acquire_permit",
	)

	releaseChannel := workflow.GetSignalChannel(
		ctx,
		"release_permit",
	)

	// 4. Create selector
	selector := workflow.NewSelector(ctx)

	// 5. Register acquire callback
	selector.AddReceive(
		acquireChannel,
		func(c workflow.ReceiveChannel, more bool) {

			var request PermitRequest

			c.Receive(ctx, &request)

			key := request.Key()

			// if its already process then don't do it

			if state.Released[key] {
				return
			}

			// Check whether the agent already holds a permit
			if _, exists := state.Holders[key]; exists {
				return
			}
			// Already waiting for a permit
			if IsQueued(state, key) {
				return
			}
			// Check available capacity
			if len(state.Holders) < state.Capacity {

				state.Holders[key] = request

				// notify the agent workflow
				err := NotifyPermitGranted(ctx, request)

				if err != nil {
					workflow.GetLogger(ctx).Error(
						"Failed to notify agent",
						"agent", key,
						"error", err,
					)
				}

				workflow.GetLogger(ctx).Info(
					"Acquire request received",
					"agent", request.Key(),
				)
			} else {

				state.Queue = append(state.Queue, request)

				workflow.GetLogger(ctx).Info(
					"Agent queued",
					"agent", key,
				)

			}
		},
	)

	// 6. Register release callback
	selector.AddReceive(
		releaseChannel,
		func(c workflow.ReceiveChannel, more bool) {

			var request PermitRequest
			c.Receive(ctx, &request)

			key := request.Key()
			state.Released[key] = true

			// Check whether the agent holds a permit
			if _, exists := state.Holders[key]; !exists {

				// check for the queued permit
				RemoveQueuedRequest(&state, key)
				return
			}

			// Release the permit
			delete(state.Holders, key)

			workflow.GetLogger(ctx).Info(
				"Permit released",
				"agent", key,
			)

			// Grant the permit to the next waiting agent
			if len(state.Queue) > 0 {

				next := state.Queue[0]

				state.Queue = state.Queue[1:]

				state.Holders[next.Key()] = next

				err := NotifyPermitGranted(ctx, next)

				if err != nil {
					workflow.GetLogger(ctx).Error(
						"Failed to notify agent",
						"agent", key,
						"error", err,
					)
				}

				workflow.GetLogger(ctx).Info(
					"Permit granted",
					"agent", next.Key(),
				)
			}
		},
	)

	// 7. Register cancellation callback
	selector.AddReceive(
		ctx.Done(),
		func(c workflow.ReceiveChannel, more bool) {},
	)

	// 8. Continuously listen for incoming signals
	for ctx.Err() == nil {
		selector.Select(ctx)
	}

	return ctx.Err()
}

func NotifyPermitGranted(
	ctx workflow.Context,
	request PermitRequest,
) error {

	future := workflow.SignalExternalWorkflow(
		ctx,
		request.WorkflowID,
		request.RunID,
		"permit_granted",
		request,
	)

	return future.Get(ctx, nil)
}

func IsQueued(state SemaphoreState, key string) bool {

	for _, request := range state.Queue {

		if request.Key() == key {
			return true
		}
	}

	return false
}

func RemoveQueuedRequest(state *SemaphoreState, key string) {

	for i, request := range state.Queue {

		if request.Key() == key {

			state.Queue = append(
				state.Queue[:i],
				state.Queue[i+1:]...,
			)

			return
		}
	}
}

func AcquirePermit(
	ctx workflow.Context,
	request PermitRequest,
) error {

	future := workflow.SignalExternalWorkflow(
		ctx,
		SemaphoreWorkflowID,
		"",
		"acquire_permit",
		request,
	)

	return future.Get(ctx, nil)
}

func WaitForPermit(ctx workflow.Context) error {

	grantChannel := workflow.GetSignalChannel(
		ctx,
		"permit_granted",
	)

	selector := workflow.NewSelector(ctx)

	var request PermitRequest

	selector.AddReceive(
		grantChannel,
		func(c workflow.ReceiveChannel, more bool) {
			c.Receive(ctx, &request)
		},
	)

	selector.AddReceive(
		ctx.Done(),
		func(c workflow.ReceiveChannel, more bool) {},
	)

	selector.Select(ctx)

	return ctx.Err()
}

func ReleasePermit(
	ctx workflow.Context,
	request PermitRequest,
) error {

	future := workflow.SignalExternalWorkflow(
		ctx,
		SemaphoreWorkflowID,
		"",
		"release_permit",
		request,
	)

	return future.Get(ctx, nil)
}

func StartSemaphore(
	ctx context.Context,
	c client.Client,
	capacity int,
) error {

	options := client.StartWorkflowOptions{
		ID:        SemaphoreWorkflowID,
		TaskQueue: "agent-queue",

		WorkflowIDReusePolicy: enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,

		WorkflowExecutionErrorWhenAlreadyStarted: true,
	}

	_, err := c.ExecuteWorkflow(
		ctx,
		options,
		SemaphoreWorkflow,
		capacity,
	)

	var alreadyStarted *serviceerror.WorkflowExecutionAlreadyStarted

	if errors.As(err, &alreadyStarted) {
		return nil
	}

	return err
}

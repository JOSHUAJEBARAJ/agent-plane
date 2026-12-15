package agentplane

import (
	"context"
	"log/slog"
	"time"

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

		// Check whether its safer to delete and delete it
		safe, err := HasNoUnresolvedProvisioning(ctx, c, request)

		if err != nil {
			slog.Warn("Failed to verify provisioning history",
				"run_id", request.RunID,
				"error", err,
			)
			continue
		}

		if !safe {
			slog.Warn("Unresolved provisioning detected",
				"run_id", request.RunID,
			)
			continue
		}

		err = CleanupOrphanedSandbox(ctx, request)

		if err != nil {
			slog.Error("Orphaned sandbox cleanup failed",
				"run_id", request.RunID,
				"error", err,
			)
			continue
		}

		slog.Info("Orphaned sandbox cleanup successful",
			"run_id", request.RunID,
		)

		// release the permit
		err = c.SignalWorkflow(
			ctx,
			SemaphoreWorkflowID,
			"",
			"release_permit",
			request,
		)

		if err != nil {
			slog.Error("Failed to release orphaned permit",
				"run_id", request.RunID,
				"error", err,
			)
			continue
		}

		slog.Info("Orphaned permit release signal sent",
			"run_id", request.RunID,
		)

	}

	for _, request := range state.Queue {

		terminal, err := IsWorkflowTerminal(ctx, c, request)

		if err != nil {
			slog.Warn("Failed to verify queued workflow",
				"run_id", request.RunID,
				"error", err,
			)
			continue
		}

		if !terminal {
			continue
		}

		safe, err := HasNoUnresolvedProvisioning(ctx, c, request)
		if err != nil || !safe {
			continue
		}

		if err := CleanupSandboxActivity(ctx, request.RunID); err != nil {
			slog.Error("Queued workflow cleanup failed",
				"run_id", request.RunID,
				"error", err,
			)
			continue
		}

		err = c.SignalWorkflow(
			ctx,
			SemaphoreWorkflowID,
			"",
			"release_permit",
			request,
		)

		if err != nil {
			slog.Error("Failed to remove abandoned request",
				"run_id", request.RunID,
				"error", err,
			)
			continue
		}

		slog.Info("Abandoned request release signal sent",
			"run_id", request.RunID,
		)
	}
	return nil
}

// clean up orphan sanbox

func CleanupOrphanedSandbox(
	ctx context.Context,
	request PermitRequest,
) error {

	return CleanupSandboxActivity(ctx, request.RunID)
}

func HasNoUnresolvedProvisioning(
	ctx context.Context,
	c client.Client,
	request PermitRequest,
) (bool, error) {

	iterator := c.GetWorkflowHistory(
		ctx,
		request.WorkflowID,
		request.RunID,
		false,
		enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT,
	)

	var scheduledEventID int64
	var attempt int32
	completed := false

	for iterator.HasNext() {
		event, err := iterator.Next()
		if err != nil {
			return false, err
		}

		switch event.GetEventType() {

		case enumspb.EVENT_TYPE_ACTIVITY_TASK_SCHEDULED:
			attrs := event.GetActivityTaskScheduledEventAttributes()

			if attrs.GetActivityType().GetName() == "ProvisionSandboxActivity" {
				if scheduledEventID != 0 {
					return false, nil
				}

				scheduledEventID = event.GetEventId()
			}

		case enumspb.EVENT_TYPE_ACTIVITY_TASK_STARTED:
			attrs := event.GetActivityTaskStartedEventAttributes()

			if scheduledEventID != 0 &&
				attrs.GetScheduledEventId() == scheduledEventID {

				attempt = attrs.GetAttempt()
			}

		case enumspb.EVENT_TYPE_ACTIVITY_TASK_COMPLETED:
			attrs := event.GetActivityTaskCompletedEventAttributes()

			if scheduledEventID != 0 &&
				attrs.GetScheduledEventId() == scheduledEventID {

				completed = true
			}
		}
	}

	if scheduledEventID == 0 {
		return true, nil
	}

	return completed && attempt == 1, nil
}

func RunReconciler(ctx context.Context, c client.Client) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	slog.Info("Reconciler started")

	for {
		reconcileCtx, cancel := context.WithTimeout(
			ctx,
			25*time.Second,
		)

		err := ReconcilePermits(reconcileCtx, c)
		cancel()

		if err != nil {
			slog.Error("Reconciliation failed",
				"error", err,
			)
		}

		select {
		case <-ctx.Done():
			slog.Info("Reconciler stopped")
			return

		case <-ticker.C:
		}
	}
}

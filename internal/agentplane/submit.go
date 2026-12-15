package agentplane

import (
	"context"
	"errors"
	"net/http"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

var ErrIdempotencyConflict = errors.New("idempotency key conflict")

func SubmitTask(
	ctx context.Context,
	c client.Client,
	taskID string,
	prompt string,
	requiresUpload bool,
	fingerprint string,
	ownerID string,
	mode ExecutionMode,
) (string, error) {

	// options
	options := client.StartWorkflowOptions{
		ID:        taskID,
		TaskQueue: "agent-queue",

		WorkflowIDReusePolicy: enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,

		WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_FAIL,

		WorkflowExecutionErrorWhenAlreadyStarted: true,

		Memo: map[string]interface{}{
			"request_fingerprint": fingerprint,
			"owner_id":            ownerID,
		},
	}
	workflowRun, err := c.ExecuteWorkflow(
		ctx,
		options,
		AgentWorkflow,
		prompt,
		requiresUpload,
		mode,
	)

	if err != nil {
		var alreadyStarted *serviceerror.WorkflowExecutionAlreadyStarted
		// check the error is service Workflow already started error or not
		if !errors.As(err, &alreadyStarted) {
			return "", err
		}
		// Verify ownership of the existing task.
		existingOwner, err := GetTaskOwner(ctx, c, taskID)

		if err != nil {
			return "", err
		}

		if existingOwner != ownerID {
			return "", &APIError{
				StatusCode: http.StatusNotFound,
				Message:    "Task not found",
			}
		}

		existingFingerprint, err := GetExistingFingerprint(
			ctx,
			c,
			taskID,
		)

		if err != nil {
			return "", err
		}

		if existingFingerprint != fingerprint {
			return "", ErrIdempotencyConflict

		}
		return taskID, nil
	}

	// Increase only for the original one

	TasksSubmitted.Inc()

	return workflowRun.GetID(), nil

}

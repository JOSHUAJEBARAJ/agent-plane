package agentplane

import (
	"context"
	"errors"
	"net/http"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
)

var ErrTaskOwnerNotFound = errors.New("task owner not found")

func GetTaskOwner(
	ctx context.Context,
	c client.Client,
	taskID string,
) (string, error) {

	resp, err := c.DescribeWorkflowExecution(ctx, taskID, "")
	if err != nil {
		return "", err
	}

	memo := resp.WorkflowExecutionInfo.GetMemo()

	payload, exists := memo.GetFields()["owner_id"]

	if !exists {
		return "", ErrTaskOwnerNotFound
	}

	var ownerID string

	err = converter.GetDefaultDataConverter().
		FromPayload(payload, &ownerID)

	if err != nil {
		return "", err
	}

	return ownerID, nil
}

func RequireTaskOwner(
	c client.Client,
	next http.HandlerFunc,
) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {

		userID, ok := GetUserID(r.Context())
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		taskID := r.PathValue("id")

		ownerID, err := GetTaskOwner(
			r.Context(),
			c,
			taskID,
		)

		if err != nil {
			if errors.Is(err, ErrTaskOwnerNotFound) {
				http.Error(w, "Task not found", http.StatusNotFound)
				return
			}

			mappedErr := MapTemporalError(err)

			var apiErr *APIError

			if errors.As(mappedErr, &apiErr) {
				http.Error(w, apiErr.Message, apiErr.StatusCode)
			} else {
				http.Error(w, "Internal server error",
					http.StatusInternalServerError)
			}
		}

		if ownerID != userID {
			http.Error(w, "Task not found", http.StatusNotFound)
			return
		}

		next.ServeHTTP(w, r)
	}
}

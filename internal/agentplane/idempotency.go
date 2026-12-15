package agentplane

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
)

func GenerateTaskID(userID, idempotencyKey string) string {
	if idempotencyKey == "" {
		return "agent-" + uuid.NewString()
	}

	input := fmt.Sprintf(
		"%d:%s:%s",
		len(userID),
		userID,
		idempotencyKey,
	)

	hash := sha256.Sum256([]byte(input))

	return "agent-" + hex.EncodeToString(hash[:])
}

// genertate the request fingerprint

func GenerateRequestFingerprint(req SubmitTaskRequest) (string, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(payload)

	return hex.EncodeToString(hash[:]), nil
}

// server
func GetExistingFingerprint(
	ctx context.Context,
	c client.Client,
	taskID string,
) (string, error) {

	response, err := c.DescribeWorkflowExecution(
		ctx,
		taskID,
		"",
	)

	if err != nil {
		return "", err
	}

	memo := response.WorkflowExecutionInfo.GetMemo()

	if memo == nil {
		return "", fmt.Errorf("workflow memo not found")
	}

	payload, exists := memo.Fields["request_fingerprint"]

	if !exists {
		return "", fmt.Errorf("request fingerprint not found")
	}

	var fingerprint string

	err = converter.GetDefaultDataConverter().FromPayload(
		payload,
		&fingerprint,
	)

	if err != nil {
		return "", err
	}

	return fingerprint, nil
}

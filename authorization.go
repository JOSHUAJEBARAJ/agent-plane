package main

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
)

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
		return "", fmt.Errorf("task owner not found")
	}

	var ownerID string

	err = converter.GetDefaultDataConverter().
		FromPayload(payload, &ownerID)

	if err != nil {
		return "", err
	}

	return ownerID, nil
}

package agentplane

import (
	"context"
	"log"
	"time"

	"go.temporal.io/sdk/client"
)

func IsWorkspaceExpired(
	ctx context.Context,
	c client.Client,
	workflowID string,
	runID string,
	retention time.Duration,
) (bool, error) {

	resp, err := c.DescribeWorkflow(
		ctx,
		workflowID,
		runID,
	)

	if err != nil {
		return false, err
	}

	info := resp.RawResponse.GetWorkflowExecutionInfo()

	if info == nil || info.CloseTime == nil {
		return false, nil
	}

	closeTime := info.CloseTime.AsTime()

	return time.Since(closeTime) >= retention, nil
}

func CleanupExpiredWorkspaces(
	ctx context.Context,
	c client.Client,
	manager *SandboxManager,
	retention time.Duration,
) error {

	workspaces, err := manager.ListWorkspaces(ctx)
	if err != nil {
		return err
	}

	for _, workspace := range workspaces {

		workflowID := workspace.Labels["agentplane.workflow_id"]
		runID := workspace.Labels["agentplane.run_id"]

		if workflowID == "" || runID == "" {
			continue
		}

		expired, err := IsWorkspaceExpired(
			ctx, c, workflowID, runID, retention,
		)

		if err != nil {
			log.Printf("Skipping %s: %v", workspace.Name, err)
			continue
		}

		if !expired {
			continue
		}

		err = manager.StopPreview(ctx, workspace.Name)
		if err != nil {
			log.Printf("Preview cleanup failed: %v", err)
			continue
		}

		err = manager.RemoveWorkspace(ctx, workspace.Name)
		if err != nil {
			log.Printf("Workspace cleanup failed: %v", err)
			continue
		}

		log.Printf("Removed workspace: %s", workspace.Name)
	}

	return nil
}

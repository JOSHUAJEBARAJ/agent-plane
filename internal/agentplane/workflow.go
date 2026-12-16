package agentplane

import (
	"encoding/json"
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func GetToolMaxAttempts(toolName string) int32 {
	switch toolName {
	// Keep the retired expose_port retry policy stable for workflow replay.
	case "read_file", "list_files", "write_file", "expose_port":
		return 3
	default:
		return 1
	}
}

func AgentWorkflow(
	ctx workflow.Context,
	prompt string,
	requiresUpload bool,
	mode ExecutionMode,
) (result string, workflowErr error) {
	// createing the Agent State

	// Time budget
	ctx, cancel := workflow.WithCancel(ctx)
	defer cancel()

	maxDuration := 5 * time.Minute
	timedOut := false

	workflow.Go(ctx, func(ctx workflow.Context) {
		timer := workflow.NewTimer(ctx, maxDuration)

		err := timer.Get(ctx, nil)

		if err == nil {
			timedOut = true
			cancel()
		}
	})

	state := AgentState{
		Status:    StatusPending,
		Iteration: 0,
	}

	// create the signale channle
	instructionChannel := workflow.GetSignalChannel(
		ctx,
		"user_instruction",
	)

	err := workflow.SetQueryHandler(
		ctx,
		"agent_state",
		func() (AgentState, error) {
			return state, nil
		},
	)

	if err != nil {
		return "", err
	}
	ctx = workflow.WithActivityOptions(
		ctx,
		workflow.ActivityOptions{
			StartToCloseTimeout: 150 * time.Second,
			RetryPolicy: &temporal.RetryPolicy{
				MaximumAttempts: 1,
			},
		},
	)

	// provision context
	provisionCtx := workflow.WithActivityOptions(
		ctx,
		workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
			RetryPolicy: &temporal.RetryPolicy{
				InitialInterval:    2 * time.Second,
				BackoffCoefficient: 2.0,
				MaximumInterval:    10 * time.Second,
				MaximumAttempts:    3,
			},
		},
	)
	// toolCtx := workflow.WithActivityOptions(
	// 	ctx,
	// 	workflow.ActivityOptions{
	// 		StartToCloseTimeout: 150 * time.Second,
	// 		HeartbeatTimeout:    30 * time.Second,
	// 		RetryPolicy: &temporal.RetryPolicy{
	// 			MaximumAttempts: 1,
	// 		},
	// 	},
	// )
	info := workflow.GetInfo(ctx)

	workflowID := info.WorkflowExecution.ID
	runID := info.WorkflowExecution.RunID

	permitRequest := PermitRequest{
		WorkflowID: info.WorkflowExecution.ID,
		RunID:      info.WorkflowExecution.RunID,
	}

	permitRequested := false
	provisionAttempted := false
	logger := workflow.GetLogger(ctx)

	metrics := workflow.GetMetricsHandler(ctx)

	metrics.Counter("agentplane_agents_started").Inc(1)

	startTime := workflow.Now(ctx)

	logger.Info("Agent execution started",
		"task_id", workflowID,
		"run_id", runID,
	)

	sandboxName := runID
	state.WorkspaceName = GetWorkspaceName(sandboxName)
	var sandboxID string

	defer func() {
		cancel() // cancelling the timeout

		if timedOut {
			result = ""
			workflowErr = temporal.NewNonRetryableApplicationError(
				"agent execution time limit exceeded",
				"AgentTimeout",
				nil,
			)
		}

		state.Status = StatusCleaningUp
		state.CurrentTool = ""

		disconnectedCtx, cancel := workflow.NewDisconnectedContext(ctx)
		defer cancel()

		cleanupCtx := workflow.WithActivityOptions(
			disconnectedCtx,
			workflow.ActivityOptions{
				StartToCloseTimeout: 30 * time.Second,
				RetryPolicy: &temporal.RetryPolicy{
					InitialInterval:    2 * time.Second,
					BackoffCoefficient: 2,
					MaximumInterval:    10 * time.Second,
					MaximumAttempts:    3,
				},
			},
		)

		// NEW: Track cleanup success
		cleanupSuccessful := true

		// NEW: Clean up only if provisioning was attempted
		if provisionAttempted {

			err := workflow.ExecuteActivity(
				cleanupCtx,
				CleanupSandboxActivity,
				sandboxName,
			).Get(cleanupCtx, nil)

			if err != nil {
				cleanupSuccessful = false

				workflow.GetLogger(ctx).Error(
					"Sandbox cleanup failed",
					"error", err,
				)
			}
		}

		// NEW: Release the semaphore permit
		if permitRequested && cleanupSuccessful {

			err := ReleasePermit(
				disconnectedCtx,
				permitRequest,
			)

			if err != nil {
				workflow.GetLogger(ctx).Error(
					"Failed to release permit",
					"error", err,
				)
			}
		}

		// Determine the final agent status
		if workflowErr != nil {
			if temporal.IsCanceledError(workflowErr) {
				state.Status = StatusCancelled
			} else {
				state.Status = StatusFailed
			}

			state.Error = workflowErr.Error()
		} else {
			state.Status = StatusCompleted
		}

		// Add the metrics
		metrics.WithTags(map[string]string{
			"status": string(state.Status),
		}).Counter("agentplane_agents_finished").Inc(1)

		metrics.WithTags(map[string]string{
			"status": string(state.Status),
		}).Timer("agentplane_agent_duration").Record(
			workflow.Now(ctx).Sub(startTime),
		)

	}()

	permitRequested = true

	if err := AcquirePermit(ctx, permitRequest); err != nil {
		return "", err
	}

	if err := WaitForPermit(ctx); err != nil {
		return "", err
	}

	provisionAttempted = true
	// update the agent state
	state.Status = StatusProvisioning
	err = workflow.ExecuteActivity(
		provisionCtx,
		ProvisionSandboxActivity,
		sandboxName,
		workflowID,
		runID,
	).Get(provisionCtx, &sandboxID)

	if err != nil {
		return "", err
	}

	if requiresUpload {
		state.Status = StatusWaitingForUpload

		uploadChannel := workflow.GetSignalChannel(
			ctx,
			"upload_complete",
		)

		var uploadedPath string

		err = workflow.Await(ctx, func() bool {
			return uploadChannel.ReceiveAsync(&uploadedPath)
		})

		if err != nil {
			return "", err
		}

		prompt = fmt.Sprintf(
			"%s\nUploaded file: %s",
			prompt,
			uploadedPath,
		)
	}
	state.Status = StatusRunning
	var tools []Tool

	err = workflow.ExecuteActivity(
		ctx,
		GetToolsActivity,
		mode,
	).Get(ctx, &tools)

	if err != nil {
		return "", err
	}

	messages := []Message{
		{
			Role:    "system",
			Content: AgentSystemPrompt,
		},
		{
			Role:    "user",
			Content: prompt,
		},
	}

	maxIterations := 10
	maxTokens := 200000

	for i := 0; i < maxIterations; i++ {
		state.Iteration = i + 1
		state.CurrentTool = ""

		logger.Info("Agent iteration started",
			"iteration", state.Iteration,
			"total_tokens", state.TotalTokens,
		)

		// recieve the message from signal

		var instruction string
		for instructionChannel.ReceiveAsync(&instruction) {
			messages = append(messages, Message{
				Role:    "user",
				Content: instruction,
			})
		}

		//var response Message

		/// check thte token limit
		if state.TotalTokens >= maxTokens {
			return "", fmt.Errorf(
				"token budget exhausted: used %d of %d tokens",
				state.TotalTokens,
				maxTokens,
			)
		}

		var llmResult LLMResult

		err = workflow.ExecuteActivity(
			ctx,
			CallLLMActivity,
			messages,
			tools,
		).Get(ctx, &llmResult)

		if err != nil {
			return "", err
		}
		state.TotalTokens += llmResult.Usage.TotalTokens
		metrics.Counter("agentplane_llm_tokens").Inc(
			int64(llmResult.Usage.TotalTokens),
		)

		response := llmResult.Message

		messages = append(messages, response)

		if len(response.ToolCalls) == 0 {
			return response.Content, nil
		}

		for _, toolCall := range response.ToolCalls {
			state.CurrentTool = toolCall.Function.Name

			toolCtx := workflow.WithActivityOptions(
				ctx,
				workflow.ActivityOptions{
					StartToCloseTimeout: 150 * time.Second,
					HeartbeatTimeout:    30 * time.Second,
					RetryPolicy: &temporal.RetryPolicy{
						InitialInterval:    2 * time.Second,
						BackoffCoefficient: 2,
						MaximumInterval:    10 * time.Second,
						MaximumAttempts: GetToolMaxAttempts(
							toolCall.Function.Name,
						),
					},
				},
			)

			var result string

			err = workflow.ExecuteActivity(
				toolCtx,
				ExecuteToolActivity,
				sandboxID,
				toolCall,
				mode,
			).Get(toolCtx, &result)

			if err != nil {
				return "", err
			}
			if toolCall.Function.Name == "register_artifact" {
				var artifact Artifact

				err := json.Unmarshal([]byte(result), &artifact)
				// if we are not getting the error we are concluding
				if err == nil {
					state.UpsertArtifact(artifact)
				}
			}

			messages = append(messages, Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: toolCall.ID,
			})

		}
	}

	return "Agent stopped: maximum iterations reached", nil

}

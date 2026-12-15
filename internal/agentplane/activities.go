package agentplane

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

func ProvisionSandboxActivity(
	ctx context.Context,
	name string,
	workflowID string,
	runID string,
) (string, error) {

	cli, err := NewClient()
	if err != nil {
		return "", err
	}
	defer cli.Close()

	manager := NewSandboxManager(cli)

	return manager.ProvisionSandbox(ctx, name, workflowID, runID)
}

func ExecuteCommandActivity(
	ctx context.Context,
	sandboxID string,
	cmd []string,
) (CommandResult, error) {

	cli, err := NewClient()
	if err != nil {
		return CommandResult{}, err
	}
	defer cli.Close()

	manager := NewSandboxManager(cli)

	return manager.ExecuteCommand(ctx, sandboxID, cmd)
}

func CallLLMActivity(
	ctx context.Context,
	messages []Message,
	tools []Tool,
) (LLMResult, error) {

	ctx, span := otel.Tracer("agentplane-llm").Start(ctx, "llm.call")
	defer span.End()

	baseURL := os.Getenv("LLM_BASE_URL")
	apiKey := os.Getenv("LLM_API_KEY")
	model := os.Getenv("LLM_MODEL")

	if baseURL == "" || apiKey == "" || model == "" {
		err := fmt.Errorf("missing LLM configuration")

		span.RecordError(err)
		span.SetStatus(codes.Error, "Invalid LLM configuration")

		return LLMResult{}, err
	}
	// set the attribute

	span.SetAttributes(
		attribute.String("llm.model", os.Getenv("LLM_MODEL")),
	)
	// 1. Call the LLM
	result, err := chat(ctx, baseURL, apiKey, model, messages, tools)

	// 2. Check for errors
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "LLM request failed")
		return LLMResult{}, err
	}

	span.SetAttributes(
		attribute.Int("llm.tokens.total", result.Usage.TotalTokens),
	)

	return result, nil
}

func ExecuteToolActivity(
	ctx context.Context,
	sandboxID string,
	toolCall ToolCall,
	mode ExecutionMode,
) (string, error) {

	ctx, span := otel.Tracer("agentplane").Start(ctx, "tool.execute")
	defer span.End()

	span.SetAttributes(
		attribute.String("tool.name", toolCall.Function.Name),
	)

	logger := activity.GetLogger(ctx)

	logger.Info("Tool execution started",
		"tool_name", toolCall.Function.Name,
		"sandbox_id", sandboxID,
	)

	start := time.Now()
	metrics := activity.GetMetricsHandler(ctx)

	status := "failed"

	defer func() {
		duration := time.Since(start)
		metrics.WithTags(map[string]string{
			"tool":   toolCall.Function.Name,
			"status": status,
		}).Counter("agentplane_tool_executions").Inc(1)
		metrics.WithTags(map[string]string{
			"tool": toolCall.Function.Name,
		}).Timer("agentplane_tool_duration").Record(duration)

		logger.Info("Tool execution finished",
			"tool_name", toolCall.Function.Name,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}()

	// check whether the tool is allowed or not
	if !IsToolAllowed(mode, toolCall.Function.Name) {
		span.SetStatus(codes.Error, "Tool permission denied")

		logger.Warn("Tool permission denied",
			"tool_name", toolCall.Function.Name,
			"execution_mode", string(mode),
		)

		return "Error: tool is not permitted in this execution mode", nil
	}

	cli, err := NewClient()
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "Docker connection failed")

		return "", err
	}
	defer cli.Close()

	manager := NewSandboxManager(cli)

	// check whehter the container is runnign or not

	id, running, err := manager.InspectSandbox(ctx, sandboxID)

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "Sandbox inspection failed")
		return "", err
	}

	if id == "" || !running {
		err := temporal.NewNonRetryableApplicationError(
			"Sandbox is missing or not running",
			"SandboxUnavailable",
			nil,
		)

		span.RecordError(err)
		span.SetStatus(codes.Error, "Sandbox unavailable")

		return "", err
	}

	registry := BuildToolRegistry(manager, sandboxID)

	registeredTool, exists := registry[toolCall.Function.Name]

	if !exists {
		span.SetStatus(codes.Error, "Unknown tool")
		return "Error: unknown tool", nil
	}

	// create the new context for the heart beat
	heartbeatCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	defer func() {
		cancel() // send when the exectuion is finised
		<-done   // make sure the cancel signal is prpogated
	}()

	activity.RecordHeartbeat(ctx, "Tool started")

	go func() {
		defer close(done) // sending the done signal to the defere to tell we are done with ccanellation
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				activity.RecordHeartbeat(ctx, "Tool executing")

			case <-heartbeatCtx.Done():
				return

			}
		}

	}()

	result, err := registeredTool.Handler(
		ctx,
		toolCall.Function.Arguments,
	)
	// checking whether the error is due to not present of the container

	id, running, inspectErr := manager.InspectSandbox(
		ctx,
		sandboxID,
	)

	if inspectErr != nil {
		span.RecordError(inspectErr)
		span.SetStatus(codes.Error, "Sandbox inspection failed")
		return "", inspectErr
	}

	if id == "" || !running {
		sandboxErr := temporal.NewNonRetryableApplicationError(
			"Sandbox lost during tool execution",
			"SandboxUnavailable",
			err,
		)

		span.RecordError(sandboxErr)
		span.SetStatus(codes.Error, "Sandbox unavailable")

		return "", sandboxErr
	}

	// We're deliberately converting handler errors into tool results so the LLM can inspect them and decide what to do next.
	if err != nil {
		// we are sending the error to the tracer to track
		span.RecordError(err)
		span.SetStatus(codes.Error, "Tool execution failed")
		return "Error: " + err.Error(), nil
	}
	status = "success"
	return result, nil
}

func GetToolsActivity(
	ctx context.Context,
	mode ExecutionMode,
) ([]Tool, error) {

	registry := BuildToolRegistry(nil, "")

	tools := []Tool{}

	for toolName, registeredTool := range registry {

		if !IsToolAllowed(mode, toolName) {
			continue
		}

		tools = append(tools, registeredTool.Definition)
	}

	return tools, nil
}

func CleanupSandboxActivity(
	ctx context.Context,
	sandboxName string,
) error {

	cli, err := NewClient()
	if err != nil {
		return err
	}

	defer cli.Close()

	manager := NewSandboxManager(cli)

	id, _, err := manager.InspectSandbox(ctx, sandboxName)
	if err != nil {
		return err
	}

	// Step 1: Remove sandbox if it exists
	if id != "" {
		if err := manager.RemoveSandbox(ctx, id); err != nil {
			return err
		}
	}

	// Step 2: Check whether the network exists
	networkName := GetSandboxNetworkName(sandboxName)

	exists, err := manager.InspectSandboxNetwork(ctx, networkName)
	if err != nil {
		return err
	}

	if !exists {
		return nil
	}

	// Step 3: Disconnect Squid
	if err := manager.DisconnectProxyFromNetwork(
		ctx, networkName,
	); err != nil {
		return err
	}

	// Step 4: Remove network
	return manager.RemoveSandboxNetwork(ctx, networkName)
}

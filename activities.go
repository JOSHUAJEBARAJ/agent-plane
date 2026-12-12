package main

import (
	"context"
	"fmt"
	"os"
)

func ProvisionSandboxActivity(
	ctx context.Context,
	name string,
) (string, error) {

	cli, err := NewClient()
	if err != nil {
		return "", err
	}
	defer cli.Close()

	manager := NewSandboxManager(cli)

	return manager.ProvisionSandbox(ctx, name)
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
) (Message, error) {

	baseURL := os.Getenv("LLM_BASE_URL")
	apiKey := os.Getenv("LLM_API_KEY")
	model := os.Getenv("LLM_MODEL")

	if baseURL == "" || apiKey == "" || model == "" {
		return Message{}, fmt.Errorf("missing LLM configuration")
	}

	return chat(baseURL, apiKey, model, messages, tools)
}

func ExecuteToolActivity(
	ctx context.Context,
	sandboxID string,
	toolCall ToolCall,
) (string, error) {

	cli, err := NewClient()
	if err != nil {
		return "", err
	}
	defer cli.Close()

	manager := NewSandboxManager(cli)

	registry := BuildToolRegistry(manager, sandboxID)

	registeredTool, exists := registry[toolCall.Function.Name]

	if !exists {
		return "Error: unknown tool", nil
	}

	result, err := registeredTool.Handler(
		ctx,
		toolCall.Function.Arguments,
	)
	// We're deliberately converting handler errors into tool results so the LLM can inspect them and decide what to do next.
	if err != nil {
		return "Error: " + err.Error(), nil
	}

	return result, nil
}

func GetToolsActivity(ctx context.Context) ([]Tool, error) {

	registry := BuildToolRegistry(nil, "")

	tools := []Tool{}

	for _, registeredTool := range registry {
		tools = append(tools, registeredTool.Definition)
	}

	return tools, nil
}

func CleanupSandboxActivity(
	ctx context.Context,
	sandboxID string,
) error {

	cli, err := NewClient()
	if err != nil {
		return err
	}

	defer cli.Close()

	manager := NewSandboxManager(cli)

	return manager.RemoveSandbox(ctx, sandboxID)
}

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

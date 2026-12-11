package main

import (
	"context"
	"encoding/json"
	"fmt"
)

type ExecuteCommandArguments struct {
	Cmd []string `json:"cmd"`
}

type WriteFileArguments struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}
type ReadFileArguments struct {
	Path string `json:"path"`
}

type ListFilesArguments struct {
	Path string `json:"path"`
}

func NewListFilesHandler(
	manager *SandboxManager,
	sandboxID string,
) ToolHandler {

	return func(ctx context.Context, arguments string) (string, error) {

		var args ListFilesArguments

		err := json.Unmarshal([]byte(arguments), &args)
		if err != nil {
			return "", err
		}

		result, err := manager.ExecuteCommand(
			ctx,
			sandboxID,
			[]string{"ls", "-la", "--", args.Path},
		)
		if err != nil {
			return "", err
		}

		data, err := json.Marshal(result)
		if err != nil {
			return "", err
		}

		return string(data), nil
	}
}

func NewStartBackgroundCommandHandler(
	manager *SandboxManager,
	sandboxID string,
) ToolHandler {

	return func(ctx context.Context, arguments string) (string, error) {

		var args ExecuteCommandArguments

		err := json.Unmarshal([]byte(arguments), &args)
		if err != nil {
			return "", err
		}

		err = manager.StartBackgroundCommand(
			ctx,
			sandboxID,
			args.Cmd,
		)
		if err != nil {
			return "", err
		}

		return "Background command started", nil
	}
}

func NewReadFileHandler(
	manager *SandboxManager,
	sandboxID string,
) ToolHandler {

	return func(ctx context.Context, arguments string) (string, error) {

		var args ReadFileArguments

		err := json.Unmarshal([]byte(arguments), &args)
		if err != nil {
			return "", err
		}

		content, err := manager.ReadFile(
			ctx,
			sandboxID,
			args.Path,
		)
		if err != nil {
			return "", err
		}

		return content, nil
	}
}

func NewExecuteCommandHandler(manager *SandboxManager, sandboxID string) ToolHandler {
	return func(ctx context.Context, arguments string) (string, error) {

		var args ExecuteCommandArguments
		err := json.Unmarshal([]byte(arguments), &args)
		if err != nil {
			return "", err
		}
		result, err := manager.ExecuteCommand(
			ctx,
			sandboxID,
			args.Cmd,
		)

		if err != nil {
			return "", err
		}

		data, err := json.Marshal(result)
		if err != nil {
			return "", err
		}

		return string(data), err

	}
}

func NewWriteFileHandler(
	manager *SandboxManager,
	sandboxID string,
) ToolHandler {

	return func(ctx context.Context, arguments string) (string, error) {

		// 1. Parse the JSON arguments

		var args WriteFileArguments

		err := json.Unmarshal([]byte(arguments), &args)
		if err != nil {
			return "", err
		}

		// 2. Call manager.WriteFile()

		err = manager.WriteFile(ctx, sandboxID, args.Path, args.Content)
		if err != nil {
			return "", err
		}

		// 3. Return a success message
		return "File Written Successfully", nil
	}
}

func NewExposePortHandler(
	manager *SandboxManager,
	sandboxID string,
) ToolHandler {

	return func(ctx context.Context, arguments string) (string, error) {

		port, err := manager.GetSandboxPort(ctx, sandboxID)
		if err != nil {
			return "", err
		}

		url := fmt.Sprintf("http://127.0.0.1:%s", port)

		return url, nil
	}
}

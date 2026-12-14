package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"
)

type ExecuteCommandArguments struct {
	Cmd []string `json:"cmd"`
}

type WriteFileArguments struct {
	Path    string  `json:"path"`
	Content *string `json:"content"`
}
type ReadFileArguments struct {
	Path string `json:"path"`
}

type ListFilesArguments struct {
	Path string `json:"path"`
}

ffunc NewListFilesHandler(
    manager *SandboxManager,
    sandboxID string,
) ToolHandler {

    return func(ctx context.Context, arguments string) (string, error) {

        var args ListFilesArguments

        err := DecodeToolArguments(arguments, &args)
        if err != nil {
            return "", err
        }

        requestedPath := args.Path

        if requestedPath == "" || requestedPath == "." {
            requestedPath = "/workspace"
        }

        safePath := "/workspace"

        if path.Clean(requestedPath) != "/workspace" {
            safePath, err = manager.ResolveWorkspacePath(
                ctx,
                sandboxID,
                requestedPath,
            )

            if err != nil {
                return "", err
            }
        }

        result, err := manager.ExecuteCommand(
            ctx,
            sandboxID,
            []string{"ls", "-la", "--", safePath},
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

		if err := DecodeToolArguments(arguments, &args); err != nil {
			return "", err
		}

		if len(args.Cmd) == 0 {
			return "", fmt.Errorf("command cannot be empty")
		}

		if strings.TrimSpace(args.Cmd[0]) == "" {
			return "", fmt.Errorf("executable name cannot be empty")
		}

		err := manager.StartBackgroundCommand(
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

		if err := DecodeToolArguments(arguments, &args); err != nil {
			return "", err
		}

		// check for path
		// Validate required field
		if strings.TrimSpace(args.Path) == "" {
			return "", fmt.Errorf("path is required")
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

func NewExecuteCommandHandler(
	manager *SandboxManager,
	sandboxID string,
) ToolHandler {

	return func(ctx context.Context, arguments string) (string, error) {

		var args ExecuteCommandArguments

		if err := DecodeToolArguments(arguments, &args); err != nil {
			return "", err
		}

		if len(args.Cmd) == 0 {
			return "", fmt.Errorf("command cannot be empty")
		}

		if strings.TrimSpace(args.Cmd[0]) == "" {
			return "", fmt.Errorf("executable name cannot be empty")
		}

		prefix := []string{
			"timeout",
			"--kill-after=5s",
			"30s",
			"--",
		}

		wrappedCmd := append(prefix, args.Cmd...)

		execCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()

		result, err := manager.ExecuteCommand(
			execCtx,
			sandboxID,
			wrappedCmd,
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

func NewWriteFileHandler(
	manager *SandboxManager,
	sandboxID string,
) ToolHandler {

	return func(ctx context.Context, arguments string) (string, error) {

		// 1. Parse the JSON arguments

		var args WriteFileArguments

		if err := DecodeToolArguments(arguments, &args); err != nil {
			return "", err
		}

		if strings.TrimSpace(args.Path) == "" {
			return "", fmt.Errorf("path is required")
		}

		if args.Content == nil {
			return "", fmt.Errorf("content is required")
		}

		// 2. Call manager.WriteFile()

		err := manager.WriteFile(ctx, sandboxID, args.Path, *args.Content)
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

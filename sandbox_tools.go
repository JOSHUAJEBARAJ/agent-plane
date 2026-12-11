package main

import (
	"context"
	"encoding/json"
)

type ExecuteCommandArguments struct {
	Cmd []string `json:"cmd"`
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
			return "", nil
		}

		return string(data), err

	}
}

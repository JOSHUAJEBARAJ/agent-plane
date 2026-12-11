package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestExecuteCommandHandler(t *testing.T) {
	ctx := context.Background()

	cli, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()

	manager := NewSandboxManager(cli)

	id, err := manager.ProvisionSandbox(ctx, "agent-test")
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := manager.RemoveSandbox(ctx, id); err != nil {
			t.Error(err)
		}
	}()

	handler := NewExecuteCommandHandler(manager, id)

	result, err := handler(
		ctx,
		`{"cmd":["echo","Hello World"]}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	var commandResult CommandResult

	if err := json.Unmarshal([]byte(result), &commandResult); err != nil {
		t.Fatal(err)
	}

	if strings.TrimSpace(commandResult.Stdout) != "Hello World" {
		t.Fatalf("unexpected stdout: %q", commandResult.Stdout)
	}

	if commandResult.ExitCode != 0 {
		t.Fatalf("unexpected exit code: %d", commandResult.ExitCode)
	}

	t.Log("Result:", result)
}

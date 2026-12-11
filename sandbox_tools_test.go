package main

import (
	"context"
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

	if strings.TrimSpace(result) != "Hello World" {
		t.Fatalf("unexpected result: %q", result)
	}

	t.Log("Result:", result)
}

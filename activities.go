package main

import "context"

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

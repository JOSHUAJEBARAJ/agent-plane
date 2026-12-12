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

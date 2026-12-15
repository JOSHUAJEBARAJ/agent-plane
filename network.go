package main

import (
	"context"

	"github.com/moby/moby/client"
)

func GetSandboxNetworkName(sandboxName string) string {
	return "agentplane-network-" + sandboxName
}

func (s *SandboxManager) CreateSandboxNetwork(
	ctx context.Context,
	name string,
) error {

	_, err := s.docker.NetworkCreate(
		ctx,
		name,
		client.NetworkCreateOptions{
			Driver:   "bridge",
			Internal: true,
			Labels: map[string]string{
				"agentplane.managed": "true",
			},
		},
	)

	return err
}

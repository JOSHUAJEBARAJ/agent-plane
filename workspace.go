package main

import (
	"context"
	"fmt"

	"github.com/moby/moby/client"
)

func GetWorkspaceName(runID string) string {
	return "agentplane-workspace-" + runID
}

func (s *SandboxManager) CreateWorkspace(
	ctx context.Context,
	name string,
) (string, error) {

	resp, err := s.docker.VolumeCreate(
		ctx,
		client.VolumeCreateOptions{
			Name:   name,
			Driver: "local",
			Labels: map[string]string{
				"agentplane.managed": "true",
			},
		},
	)

	if err != nil {
		return "", fmt.Errorf("create workspace: %w", err)
	}

	return resp.Volume.Name, nil
}

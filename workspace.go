package main

import (
	"context"
	"fmt"
	"strings"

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

func (s *SandboxManager) ResolveArtifactPath(
	ctx context.Context,
	sandboxID string,
	filePath string,
) (string, error) {

	result, err := s.ExecuteCommand(
		ctx,
		sandboxID,
		[]string{"realpath", "-e", "--", filePath},
	)

	if err != nil {
		return "", err
	}

	if result.ExitCode != 0 {
		return "", fmt.Errorf("invalid artifact path: %s", result.Stderr)
	}

	resolvedPath := strings.TrimSpace(result.Stdout)

	if !strings.HasPrefix(resolvedPath, "/workspace/") {
		return "", fmt.Errorf("artifact must be inside /workspace")
	}

	return resolvedPath, nil
}

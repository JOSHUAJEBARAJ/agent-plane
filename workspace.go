package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/moby/moby/client"
)

type RegisterArtifactArguments struct {
	Path        string `json:"path"`
	Description string `json:"description"`
}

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

func (s *SandboxManager) GetArtifactMetadata(
	ctx context.Context,
	sandboxID string,
	filePath string,
	description string,
) (Artifact, error) {

	resolvedPath, err := s.ResolveArtifactPath(
		ctx, sandboxID, filePath,
	)
	if err != nil {
		return Artifact{}, err
	}

	result, err := s.ExecuteCommand(
		ctx,
		sandboxID,
		[]string{"test", "-f", resolvedPath},
	)
	if err != nil {
		return Artifact{}, err
	}

	if result.ExitCode != 0 {
		return Artifact{}, fmt.Errorf("artifact must be a regular file")
	}

	result, err = s.ExecuteCommand(
		ctx,
		sandboxID,
		[]string{"stat", "-c", "%s", "--", resolvedPath},
	)
	if err != nil {
		return Artifact{}, err
	}

	if result.ExitCode != 0 {
		return Artifact{}, fmt.Errorf("failed to get artifact size")
	}

	size, err := strconv.ParseInt(
		strings.TrimSpace(result.Stdout), 10, 64,
	)
	if err != nil {
		return Artifact{}, err
	}

	return Artifact{
		Name:        path.Base(resolvedPath),
		Path:        resolvedPath,
		Description: description,
		Size:        size,
	}, nil
}

func NewRegisterArtifactHandler(
	manager *SandboxManager,
	sandboxID string,
) ToolHandler {

	return func(ctx context.Context, arguments string) (string, error) {

		var args RegisterArtifactArguments

		err := json.Unmarshal([]byte(arguments), &args)
		if err != nil {
			return "", err
		}

		artifact, err := manager.GetArtifactMetadata(
			ctx,
			sandboxID,
			args.Path,
			args.Description,
		)
		if err != nil {
			return "", err
		}

		data, err := json.Marshal(artifact)
		if err != nil {
			return "", err
		}

		return string(data), nil
	}
}

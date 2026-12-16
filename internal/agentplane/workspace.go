package agentplane

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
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
	workflowID string,
	runID string,
) (string, error) {

	resp, err := s.docker.VolumeCreate(
		ctx,
		client.VolumeCreateOptions{
			Name:   name,
			Driver: "local",
			Labels: map[string]string{
				"agentplane.managed":     "true",
				"agentplane.workflow_id": workflowID,
				"agentplane.run_id":      runID,
			},
		},
	)

	if err != nil {
		return "", fmt.Errorf("create workspace: %w", err)
	}

	return resp.Volume.Name, nil
}

func (s *SandboxManager) ResolveWorkspacePath(
	ctx context.Context,
	sandboxID string,
	filePath string,
) (string, error) {

	safePath, err := ValidateWorkspacePath(filePath)
	if err != nil {
		return "", err
	}

	result, err := s.ExecuteCommand(
		ctx,
		sandboxID,
		[]string{"realpath", "-e", "--", safePath},
	)

	if err != nil {
		return "", err
	}

	if result.ExitCode != 0 {
		return "", fmt.Errorf("invalid workspace path: %s", result.Stderr)
	}

	if result.StdoutTruncated {
		return "", fmt.Errorf("resolved path truncated")
	}

	resolvedPath := strings.TrimSuffix(result.Stdout, "\n")

	if !strings.HasPrefix(resolvedPath, "/workspace/") {
		return "", fmt.Errorf("path outside workspace")
	}

	return resolvedPath, nil
}

func (s *SandboxManager) GetArtifactMetadata(
	ctx context.Context,
	sandboxID string,
	filePath string,
	description string,
) (Artifact, error) {

	resolvedPath, err := s.ResolveWorkspacePath(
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

		if err := DecodeToolArguments(arguments, &args); err != nil {
			return "", err
		}

		if strings.TrimSpace(args.Path) == "" {
			return "", fmt.Errorf("path is required")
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

func (s *SandboxManager) CreateDownloadContainer(
	ctx context.Context,
	workspaceName string,
) (string, error) {

	err := s.ValidateWorkspace(ctx, workspaceName)
	if err != nil {
		return "", err
	}

	// Create the temporary container
	resp, err := s.docker.ContainerCreate(
		ctx,
		client.ContainerCreateOptions{
			Image: "python:3.12-slim",

			Config: &container.Config{
				Cmd:        []string{"sleep", "infinity"},
				WorkingDir: "/workspace",
			},

			HostConfig: &container.HostConfig{
				NetworkMode: "none",

				Mounts: []mount.Mount{
					{
						Type:     mount.TypeVolume,
						Source:   workspaceName,
						Target:   "/workspace",
						ReadOnly: true,
						VolumeOptions: &mount.VolumeOptions{
							NoCopy: true,
						},
					},
				},
			},
		},
	)

	if err != nil {
		return "", err
	}

	return resp.ID, nil
}

func (s *SandboxManager) ValidateWorkspace(
	ctx context.Context,
	workspaceName string,
) error {
	resp, err := s.docker.VolumeInspect(ctx, workspaceName, client.VolumeInspectOptions{})
	if err != nil {
		return fmt.Errorf("inspect workspace: %w", err)
	}

	if resp.Volume.Labels["agentplane.managed"] != "true" {
		return fmt.Errorf("volume is not managed by AgentPlane")
	}

	return nil
}

// download to writer

func (s *SandboxManager) DownloadToWriter(
	ctx context.Context,
	workspaceName string,
	artifact Artifact,
	writer io.Writer,
) error {

	containerID, err := s.CreateDownloadContainer(
		ctx,
		workspaceName,
	)
	if err != nil {
		return err
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			30*time.Second,
		)
		defer cancel()

		if err := s.RemoveSandbox(cleanupCtx, containerID); err != nil {
			log.Printf("Download container cleanup failed: %v", err)
		}
	}()

	err = s.StartSandbox(ctx, containerID)
	if err != nil {
		return err
	}

	metadata, err := s.GetArtifactMetadata(
		ctx,
		containerID,
		artifact.Path,
		artifact.Description,
	)
	if err != nil {
		return err
	}

	resp, err := s.docker.CopyFromContainer(
		ctx,
		containerID,
		client.CopyFromContainerOptions{
			SourcePath: metadata.Path,
		},
	)
	if err != nil {
		return err
	}
	defer resp.Content.Close()

	tarReader := tar.NewReader(resp.Content)

	header, err := tarReader.Next()
	if err != nil {
		return err
	}

	if header.Typeflag != tar.TypeReg {
		return fmt.Errorf("artifact is not a regular file")
	}
	// fmt.Printf("Registered artifact size: %d\n", artifact.Size)
	// fmt.Printf("Current artifact size: %d\n", metadata.Size)
	// fmt.Printf("TAR header size: %d\n", header.Size)
	written, err := io.Copy(writer, tarReader)
	if err != nil {
		return err
	}

	if written != header.Size {
		return fmt.Errorf(
			"incomplete download: expected %d bytes, got %d",
			header.Size,
			written,
		)
	}

	fmt.Printf("Downloaded %d bytes\n", written)

	return nil
}

// orchestrator for the whole downloads

func (s *SandboxManager) DownloadArtifact(
	ctx context.Context,
	workspaceName string,
	artifact Artifact,
	destination string,
) error {

	file, err := os.OpenFile(
		destination,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0644,
	)
	if err != nil {
		return err
	}

	err = s.DownloadToWriter(
		ctx,
		workspaceName,
		artifact,
		file,
	)

	closeErr := file.Close()

	if err != nil {
		os.Remove(destination)
		return err
	}

	if closeErr != nil {
		os.Remove(destination)
		return closeErr
	}

	return nil
}

func (s *SandboxManager) CreateUploadContainer(
	ctx context.Context,
	workspaceName string,
) (string, error) {

	err := s.ValidateWorkspace(ctx, workspaceName)
	if err != nil {
		return "", err
	}

	resp, err := s.docker.ContainerCreate(
		ctx,
		client.ContainerCreateOptions{
			Image: "python:3.12-slim",
			Config: &container.Config{
				Cmd:        []string{"sleep", "infinity"},
				WorkingDir: "/workspace",
			},
			HostConfig: &container.HostConfig{
				NetworkMode: "none",
				Mounts: []mount.Mount{
					{
						Type:     mount.TypeVolume,
						Source:   workspaceName,
						Target:   "/workspace",
						ReadOnly: false,
						VolumeOptions: &mount.VolumeOptions{
							NoCopy: true,
						},
					},
				},
			},
		},
	)

	if err != nil {
		return "", err
	}

	return resp.ID, nil
}

//- Open the local file.
// - Obtain its filename and size.
//- Pass the file to UploadFromReader().
//

func (s *SandboxManager) UploadFile(
	ctx context.Context,
	workspaceName string,
	localPath string,
) (string, error) {

	file, err := os.Open(localPath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", err
	}

	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("upload must be a regular file")
	}

	return s.UploadFromReader(
		ctx,
		workspaceName,
		filepath.Base(localPath),
		info.Size(),
		file,
	)
}

func (s *SandboxManager) UploadFromReader(
	ctx context.Context,
	workspaceName string,
	filename string,
	size int64,
	reader io.Reader,
) (string, error) {

	containerID, err := s.CreateUploadContainer(
		ctx,
		workspaceName,
	)
	if err != nil {
		return "", err
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			30*time.Second,
		)
		defer cancel()

		if err := s.RemoveSandbox(cleanupCtx, containerID); err != nil {
			log.Printf("Upload container cleanup failed: %v", err)
		}
	}()

	err = s.StartSandbox(ctx, containerID)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	tarWriter := tar.NewWriter(&buf)

	header := &tar.Header{
		Name:     filename,
		Mode:     0644,
		Size:     size,
		Uid:      1000,
		Gid:      1000,
		Typeflag: tar.TypeReg,
	}

	if err := tarWriter.WriteHeader(header); err != nil {
		return "", err
	}

	if _, err := io.Copy(tarWriter, reader); err != nil {
		return "", err
	}

	if err := tarWriter.Close(); err != nil {
		return "", err
	}

	_, err = s.docker.CopyToContainer(
		ctx,
		containerID,
		client.CopyToContainerOptions{
			DestinationPath: "/workspace",
			Content:         &buf,
			CopyUIDGID:      true,
		},
	)

	if err != nil {
		return "", err
	}

	return path.Join("/workspace", filename), nil
}

func (s *SandboxManager) CreatePreviewContainer(
	ctx context.Context,
	workspaceName string,
) (string, error) {

	err := s.ValidateWorkspace(ctx, workspaceName)
	if err != nil {
		return "", err
	}
	entry, err := s.FindPreviewEntryPoint(ctx, workspaceName)
	if err != nil {
		return "", err
	}

	resp, err := s.docker.ContainerCreate(
		ctx,
		client.ContainerCreateOptions{
			Image: "python:3.12-slim",
			Name:  GetPreviewName(workspaceName),
			Config: &container.Config{
				Labels: map[string]string{
					"agentplane.managed":       "true",
					"agentplane.type":          "preview",
					"agentplane.preview-root":  "auto-v2",
					"agentplane.preview-entry": entry.Filename,
				},
				Cmd: []string{
					"python", "-m", "http.server",
					"8080", "--bind", "0.0.0.0",
					"--directory", entry.Directory,
				},
				WorkingDir: "/workspace",
				ExposedPorts: network.PortSet{
					network.MustParsePort("8080/tcp"): struct{}{},
				},
			},
			HostConfig: &container.HostConfig{
				Mounts: []mount.Mount{
					{
						Type:     mount.TypeVolume,
						Source:   workspaceName,
						Target:   "/workspace",
						ReadOnly: true,
						VolumeOptions: &mount.VolumeOptions{
							NoCopy: true,
						},
					},
				},
				PortBindings: network.PortMap{
					network.MustParsePort("8080/tcp"): []network.PortBinding{
						{
							HostIP:   netip.MustParseAddr("127.0.0.1"),
							HostPort: "",
						},
					},
				},
			},
		},
	)

	if err != nil {
		return "", err
	}

	return resp.ID, nil
}

func (s *SandboxManager) StartPreview(
	ctx context.Context,
	workspaceName string,
) (string, error) {
	previewName := GetPreviewName(workspaceName)

	containerID, running, err := s.InspectSandbox(
		ctx,
		previewName,
	)

	if err != nil {
		return "", err
	}
	// check whether its created or not
	// Replace previews created before automatic document-root selection.
	if containerID != "" {
		info, err := s.docker.ContainerInspect(ctx, containerID, client.ContainerInspectOptions{})
		if err != nil {
			return "", err
		}
		if info.Container.Config.Labels["agentplane.preview-root"] != "auto-v2" {
			if err := s.RemoveSandbox(ctx, containerID); err != nil {
				return "", err
			}
			containerID, running = "", false
		}
	}
	created := false
	if containerID == "" {
		containerID, err = s.CreatePreviewContainer(
			ctx,
			workspaceName,
		)

		if err != nil {
			return "", err
		}
		created = true
	}

	if !running {
		err = s.StartSandbox(ctx, containerID)

		if err != nil {
			return "", err
		}
	}

	// err = s.StartSandbox(ctx, containerID)
	// if err != nil {
	// 	return "", err
	// }

	success := false
	defer func() {
		if !success && created {
			cleanupCtx, cancel := context.WithTimeout(
				context.Background(),
				30*time.Second,
			)
			defer cancel()

			if err := s.RemoveSandbox(cleanupCtx, containerID); err != nil {
				log.Printf("Preview cleanup failed: %v", err)
			}

		}
	}()

	port, err := s.GetSandboxPort(ctx, containerID)
	if err != nil {
		return "", err
	}

	previewURL := fmt.Sprintf(
		"http://localhost:%s",
		port,
	)

	info, err := s.docker.ContainerInspect(ctx, containerID, client.ContainerInspectOptions{})
	if err != nil {
		return "", err
	}
	if filename := info.Container.Config.Labels["agentplane.preview-entry"]; filename != "" && filename != "index.html" {
		previewURL += "/" + url.PathEscape(filename)
	}

	err = s.WaitForContainerReady(ctx, containerID)
	if err != nil {
		return "", err
	}

	success = true

	return previewURL, nil
}

func GetPreviewName(workspaceName string) string {
	return "preview-" + workspaceName
}

func (s *SandboxManager) StopPreview(
	ctx context.Context,
	workspaceName string,
) error {

	previewName := GetPreviewName(workspaceName)

	containerID, _, err := s.InspectSandbox(
		ctx,
		previewName,
	)

	if err != nil {
		return err
	}

	if containerID == "" {
		return nil
	}

	return s.RemoveSandbox(ctx, containerID)
}

func (s *SandboxManager) ListWorkspaces(ctx context.Context) ([]volume.Volume, error) {
	resp, err := s.docker.VolumeList(ctx, client.VolumeListOptions{
		Filters: client.Filters{
			"label": {
				"agentplane.managed=true": true,
			},
		},
	})

	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}

	return resp.Items, nil
}

func (s *SandboxManager) RemoveWorkspace(
	ctx context.Context,
	workspaceName string,
) error {

	if err := s.ValidateWorkspace(ctx, workspaceName); err != nil {
		return err
	}

	_, err := s.docker.VolumeRemove(
		ctx,
		workspaceName,
		client.VolumeRemoveOptions{
			Force: false,
		},
	)

	if err != nil {
		return fmt.Errorf("remove workspace: %w", err)
	}

	return nil
}

func (s *SandboxManager) CreateWorkspaceInitContainer(
	ctx context.Context,
	workspaceName string,
) (string, error) {

	resp, err := s.docker.ContainerCreate(
		ctx,
		client.ContainerCreateOptions{
			Config: &container.Config{
				Image: "python:3.12-slim",
				User:  "0:0",
				Cmd: []string{
					"chown",
					"1000:1000",
					"/workspace",
				},
			},
			HostConfig: &container.HostConfig{
				NetworkMode: "none",
				CapDrop:     []string{"ALL"},
				CapAdd:      []string{"CHOWN"},
				Mounts: []mount.Mount{
					{
						Type:   mount.TypeVolume,
						Source: workspaceName,
						Target: "/workspace",
						VolumeOptions: &mount.VolumeOptions{
							NoCopy: true,
						},
					},
				},
			},
		},
	)

	if err != nil {
		return "", err
	}

	return resp.ID, nil
}

func (s *SandboxManager) WaitForContainer(
	ctx context.Context,
	containerID string,
) error {

	result := s.docker.ContainerWait(
		ctx,
		containerID,
		client.ContainerWaitOptions{},
	)

	errCh := result.Error
	statusCh := result.Result

	for {
		select {
		case err, ok := <-errCh:
			if !ok {
				errCh = nil
				continue
			}

			if err != nil {
				return err
			}

		case status, ok := <-statusCh:
			if !ok {
				return fmt.Errorf(
					"container wait closed without exit status",
				)
			}

			slog.Info("container exited",
				"container", containerID,
				"exit_code", status.StatusCode,
			)

			if status.StatusCode != 0 {
				return fmt.Errorf(
					"container exited with code %d",
					status.StatusCode,
				)
			}

			return nil

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *SandboxManager) InitializeWorkspaceOwnership(
	ctx context.Context,
	workspaceName string,
) error {

	id, err := s.CreateWorkspaceInitContainer(ctx, workspaceName)
	if err != nil {
		return err
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			30*time.Second,
		)
		defer cancel()

		if err := s.RemoveSandbox(cleanupCtx, id); err != nil {
			slog.Error("workspace init cleanup failed", "error", err)
		}
	}()

	if err := s.StartSandbox(ctx, id); err != nil {
		return err
	}

	if err := s.WaitForContainer(ctx, id); err != nil {
		return err
	}

	slog.Info("workspace ownership initialized",
		"workspace", workspaceName,
		"container", id,
	)

	return nil
}

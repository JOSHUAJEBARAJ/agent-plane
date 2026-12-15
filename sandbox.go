package main

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"path"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

type CommandResult struct {
	Stdout          string
	Stderr          string
	ExitCode        int
	StdoutTruncated bool `json:"stdout_truncated"`
	StderrTruncated bool `json:"stderr_truncated"`
}

func NewClient() (*client.Client, error) {
	cli, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	_, err = cli.Ping(ctx, client.PingOptions{})
	if err != nil {
		cli.Close()
		return nil, fmt.Errorf("docker unavailable: %w", err)
	}

	return cli, nil
}

type SandboxManager struct {
	docker *client.Client
}

func NewSandboxManager(cli *client.Client) *SandboxManager {
	return &SandboxManager{
		docker: cli,
	}
}

func (s *SandboxManager) CreateSandbox(
	ctx context.Context,
	name string,
	workspaceName string,
) (string, error) {
	pidsLimit := int64(100)
	resp, err := s.docker.ContainerCreate(
		ctx,
		client.ContainerCreateOptions{
			Name: name,
			// Image: "ubuntu:24.04",
			Image: "python:3.12-slim",
			HostConfig: &container.HostConfig{
				CapDrop: []string{"ALL"},
				SecurityOpt: []string{
					"no-new-privileges:true",
				},
				NetworkMode: container.NetworkMode(
					GetSandboxNetworkName(name),
				),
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
				PortBindings: network.PortMap{
					network.MustParsePort("8080/tcp"): []network.PortBinding{
						{
							HostIP:   netip.MustParseAddr("127.0.0.1"),
							HostPort: "",
						},
					},
				},
				Resources: container.Resources{
					Memory:     512 * 1024 * 1024,
					NanoCPUs:   1_000_000_000,
					PidsLimit:  &pidsLimit,
					MemorySwap: 512 * 1024 * 1024,
				},
			},
			Config: &container.Config{
				User:       "1000:1000",
				WorkingDir: "/workspace",
				ExposedPorts: network.PortSet{
					network.MustParsePort("8080/tcp"): {},
				},
				Env: []string{
					"HOME=/workspace",
					"PATH=/workspace/.local/bin:/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin",
					"HTTP_PROXY=http://agentplane-proxy:3128",
					"HTTPS_PROXY=http://agentplane-proxy:3128",
					"http_proxy=http://agentplane-proxy:3128",
					"https_proxy=http://agentplane-proxy:3128",
				},
				Cmd: []string{"sleep", "infinity"},
				Labels: map[string]string{
					"agentplane.managed": "true",
				},
			},
		},
	)

	if err != nil {
		return "", fmt.Errorf("create container: %w", err)
	}

	return resp.ID, nil
}

func (s *SandboxManager) StartSandbox(
	ctx context.Context,
	id string,
) error {

	_, err := s.docker.ContainerStart(
		ctx,
		id,
		client.ContainerStartOptions{},
	)

	if err != nil {
		return fmt.Errorf("start sandbox: %w", err)
	}

	return nil
}

func (s *SandboxManager) RemoveSandbox(
	ctx context.Context,
	id string,
) error {

	_, err := s.docker.ContainerRemove(
		ctx,
		id,
		client.ContainerRemoveOptions{
			Force: true,
		},
	)

	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("remove sandbox: %w", err)
	}

	return nil
}

func (s *SandboxManager) ProvisionSandbox(
	ctx context.Context,
	name string,
	workflowID string,
	runID string,
) (string, error) {
	// create hte network

	networkName := GetSandboxNetworkName(name)

	if err := s.EnsureSandboxNetwork(ctx, networkName); err != nil {
		return "", fmt.Errorf("ensure sandbox network: %w", err)
	}

	if err := s.ConnectProxyToNetwork(ctx, networkName); err != nil {
		return "", fmt.Errorf("connect proxy: %w", err)
	}

	// Check whether the container already exists
	workspaceName := GetWorkspaceName(name)
	_, err := s.CreateWorkspace(ctx, workspaceName, workflowID, runID)
	if err != nil {
		return "", err
	}

	// add the init container
	if err := s.InitializeWorkspaceOwnership(
		ctx,
		workspaceName,
	); err != nil {
		return "", fmt.Errorf(
			"initialize workspace ownership: %w", err,
		)
	}

	id, running, err := s.InspectSandbox(ctx, name)
	if err != nil {
		return "", err
	}

	// Create the container if it doesn't exist
	if id == "" {
		id, err = s.CreateSandbox(ctx, name, workspaceName)
		if err != nil {
			return "", err
		}
	}

	// Start the container if it is not running
	if !running {
		err = s.StartSandbox(ctx, id)

		if err != nil {
			// Clean up the container if starting fails
			// Removing the logic to the main
			// cleanupCtx, cancel := context.WithTimeout(
			// 	context.Background(),
			// 	10*time.Second,
			// )
			// defer cancel()

			// cleanupErr := s.RemoveSandbox(cleanupCtx, id)
			// if cleanupErr != nil {
			// 	return "", errors.Join(err, cleanupErr)
			// }

			return "", err
		}
	}

	return id, nil
}

func (s *SandboxManager) ExecuteCommand(
	ctx context.Context,
	id string,
	cmd []string,
) (CommandResult, error) {

	resp, err := s.docker.ExecCreate(
		ctx,
		id,
		client.ExecCreateOptions{
			Cmd:          cmd,
			AttachStdout: true,
			AttachStderr: true,
		},
	)
	if err != nil {
		return CommandResult{}, fmt.Errorf("Create exec :%w", err)
	}
	// _, err = s.docker.ExecStart(ctx, resp.ID, client.ExecStartOptions{Detach: false})
	// if err != nil {
	// 	return fmt.Errorf("Start exec :%w", err)
	// }

	attachResp, err := s.docker.ExecAttach(
		ctx,
		resp.ID,
		client.ExecAttachOptions{},
	)
	if err != nil {
		return CommandResult{}, fmt.Errorf("attach exec: %w", err)
	}
	defer attachResp.Close()

	// make the stdcopy as the context aware

	done := make(chan struct{})
	defer close(done)

	go func() {
		select {
		case <-ctx.Done():
			attachResp.Close()

		case <-done:
			return
		}
	}()

	// reading from the stream
	const maxOutputSize = 1024 * 1024

	stdout := NewBoundedBuffer(maxOutputSize)
	stderr := NewBoundedBuffer(maxOutputSize)

	_, err = stdcopy.StdCopy(
		stdout,
		stderr,
		attachResp.Reader,
	)
	// When the context expires, our watcher closes the Docker connection. Consequently, StdCopy() might return an errror so we want to capture it
	if ctx.Err() != nil {
		return CommandResult{}, fmt.Errorf(
			"command execution interrupted: %w",
			ctx.Err(),
		)
	}

	if err != nil {
		return CommandResult{}, fmt.Errorf("read exec output: %w", err)
	}

	inspectResp, err := s.docker.ExecInspect(
		ctx,
		resp.ID,
		client.ExecInspectOptions{},
	)
	if err != nil {
		return CommandResult{}, fmt.Errorf("inspect exec: %w", err)
	}

	return CommandResult{
		Stdout:          stdout.String(),
		Stderr:          stderr.String(),
		ExitCode:        inspectResp.ExitCode,
		StdoutTruncated: stdout.Truncated(),
		StderrTruncated: stderr.Truncated(),
	}, nil

}

func (s *SandboxManager) WriteFile(
	ctx context.Context,
	id string,
	filePath string,
	content string,
) error {
	// shows me the last path add it to the header
	// filename := path.Base(filePath)
	// // remove the file name so we can use it as destination
	// dir := path.Dir(filePath)
	// here we are validating whether the write path is /workspace or not
	safePath, err := ValidateWorkspacePath(filePath)
	if err != nil {
		return err
	}

	filename := path.Base(safePath)
	dir := path.Dir(safePath)
	// check whether the directory is symlink if yes what its resolving to
	// we are keeping the /workspace as the trusted valid
	if dir != "/workspace" {
		dir, err = s.ResolveWorkspacePath(ctx, id, dir)
		if err != nil {
			return err
		}
	}

	// check whether the destination file is the symlink
	destination := path.Join(dir, filename)

	result, err := s.ExecuteCommand(
		ctx,
		id,
		[]string{"test", "-L", destination},
	)

	if err != nil {
		return err
	}

	if result.ExitCode == 0 {
		return fmt.Errorf("writing to symbolic links is not allowed")
	}

	if result.ExitCode != 1 {
		return fmt.Errorf("failed to validate destination")
	}

	// in memory tar file
	var buf bytes.Buffer

	const maxWriteSize = 1024 * 1024 // 1 MiB

	if len(content) > maxWriteSize {
		return fmt.Errorf(
			"content exceeds maximum write size of %d bytes",
			maxWriteSize,
		)
	}

	tw := tar.NewWriter(&buf)
	header := &tar.Header{
		Name: filename,
		Mode: 0644,
		Size: int64(len(content)),
		Uid:  1000,
		Gid:  1000,
	}

	// write the header

	err = tw.WriteHeader(header)
	if err != nil {
		return fmt.Errorf("write tar header: %w", err)
	}

	_, err = tw.Write([]byte(content))
	if err != nil {
		return fmt.Errorf("write tar content: %w", err)
	}
	err = tw.Close()
	if err != nil {
		return fmt.Errorf("close tar writer: %w", err)
	}

	_, err = s.docker.CopyToContainer(
		ctx,
		id,
		client.CopyToContainerOptions{
			CopyUIDGID:      true,
			DestinationPath: dir,
			Content:         &buf,
		},
	)
	if err != nil {
		return fmt.Errorf("copy file to sandbox: %w", err)
	}

	return nil

}

func (s *SandboxManager) ReadFile(
	ctx context.Context,
	id string,
	filePath string,
) (string, error) {

	// validate the path

	safePath, err := s.ResolveWorkspacePath(ctx, id, filePath)
	if err != nil {
		return "", err
	}

	resp, err := s.docker.CopyFromContainer(
		ctx,
		id,
		client.CopyFromContainerOptions{
			SourcePath: safePath,
		},
	)
	if err != nil {
		return "", fmt.Errorf("copy from sandbox: %w", err)
	}

	defer resp.Content.Close()

	// tar reader

	tr := tar.NewReader(resp.Content)

	header, err := tr.Next()
	if err != nil {
		return "", fmt.Errorf("read tar header: %w", err)
	}
	if header.Typeflag != tar.TypeReg {
		return "", fmt.Errorf("not a regular file: %s", filePath)
	}
	const maxFileSize = 1024 * 1024 // 1 MiB

	if header.Size > maxFileSize {
		return "", fmt.Errorf(
			"file exceeds maximum allowed size of %d bytes",
			maxFileSize,
		)
	}

	data, err := io.ReadAll(tr)
	if err != nil {
		return "", fmt.Errorf("read file content: %w", err)
	}

	return string(data), nil

}

// Get the sandbox port

func (s *SandboxManager) GetSandboxPort(ctx context.Context, id string) (string, error) {
	resp, err := s.docker.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return "", fmt.Errorf("Inspect sandbox %w", err)
	}
	ports := resp.Container.NetworkSettings.Ports

	bindings := ports[network.MustParsePort("8080/tcp")]
	if len(bindings) == 0 {
		return "", fmt.Errorf("no port binding found")
	}

	return bindings[0].HostPort, nil
}

func (s *SandboxManager) StartBackgroundCommand(
	ctx context.Context,
	id string,
	cmd []string,
) error {
	resp, err := s.docker.ExecCreate(
		ctx,
		id,
		client.ExecCreateOptions{
			Cmd: cmd,
		},
	)
	if err != nil {
		return fmt.Errorf("create background exec: %w", err)
	}

	_, err = s.docker.ExecStart(
		ctx,
		resp.ID,
		client.ExecStartOptions{
			Detach: true,
		},
	)
	if err != nil {
		return fmt.Errorf("start background exec: %w", err)
	}

	return nil
}

func WaitForReady(ctx context.Context, url string) error {
	httpClient := &http.Client{
		Timeout: 2 * time.Second,
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodGet,
			url,
			nil,
		)
		if err != nil {
			return err
		}

		resp, err := httpClient.Do(req)

		if err == nil {
			resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf(
				"readiness check failed: %w", ctx.Err(),
			)

		case <-ticker.C:
			// Retry the request
		}
	}
}

func (s *SandboxManager) InspectSandbox(
	ctx context.Context,
	name string,
) (string, bool, error) {
	resp, err := s.docker.ContainerInspect(
		ctx,
		name,
		client.ContainerInspectOptions{},
	)

	if err != nil {
		// check fi the error is 404
		if errdefs.IsNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if resp.Container.Config.Labels["agentplane.managed"] != "true" {
		return "", false, fmt.Errorf(
			"container %s is not managed by AgentPlane",
			name,
		)
	}

	return resp.Container.ID,
		resp.Container.State.Running,
		nil

}

func run() error {
	cli, err := NewClient()
	if err != nil {
		return err
	}
	defer cli.Close()

	manager := NewSandboxManager(cli)

	ctx := context.Background()
	name := "agent-sandbox-1"

	id, err := manager.ProvisionSandbox(ctx, name, "", "")
	if err != nil {
		return err
	}

	fmt.Println("Sandbox provisioned:", id)
	err = manager.StartBackgroundCommand(
		ctx,
		id,
		[]string{
			"python3",
			"-m",
			"http.server",
			"8080",
			"--bind",
			"0.0.0.0",
			"--directory",
			"/tmp",
		},
	)
	if err != nil {
		return err
	}

	port, err := manager.GetSandboxPort(ctx, id)
	if err != nil {
		return err
	}

	previewURL := fmt.Sprintf("http://localhost:%s", port)

	readyCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err = WaitForReady(readyCtx, previewURL)
	if err != nil {
		return err
	}

	fmt.Println("Sandbox application is ready:", previewURL)
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cancel()

		err := manager.RemoveSandbox(cleanupCtx, id)
		if err != nil {
			log.Printf("Sandbox cleanup failed: %v", err)
		}
	}()

	return nil

}

func sandBoxMain() {

	if err := run(); err != nil {
		log.Fatal(err)
	}

}

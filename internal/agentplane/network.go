package agentplane

import (
	"context"
	"fmt"

	"github.com/containerd/errdefs"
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

func (s *SandboxManager) InspectSandboxNetwork(
	ctx context.Context,
	name string,
) (bool, error) {

	resp, err := s.docker.NetworkInspect(
		ctx,
		name,
		client.NetworkInspectOptions{},
	)

	if err != nil {
		if errdefs.IsNotFound(err) {
			return false, nil
		}

		return false, err
	}

	network := resp.Network

	if network.Labels["agentplane.managed"] != "true" {
		return false, fmt.Errorf("network is not managed by AgentPlane")
	}

	if network.Driver != "bridge" {
		return false, fmt.Errorf("invalid network driver")
	}

	if !network.Internal {
		return false, fmt.Errorf("network is not internal")
	}

	return true, nil
}

func (s *SandboxManager) EnsureSandboxNetwork(
	ctx context.Context,
	name string,
) error {

	exists, err := s.InspectSandboxNetwork(ctx, name)

	if err != nil {
		return err
	}

	if exists {
		return nil
	}

	return s.CreateSandboxNetwork(ctx, name)
}

const ProxyContainerName = "agentplane-proxy"

// connect the internal proxy container with the internal network
func (s *SandboxManager) ConnectProxyToNetwork(
	ctx context.Context,
	networkName string,
) error {

	resp, err := s.docker.NetworkInspect(
		ctx,
		networkName,
		client.NetworkInspectOptions{},
	)

	if err != nil {
		return err
	}

	for _, container := range resp.Network.Containers {
		if container.Name == ProxyContainerName {
			return nil
		}
	}

	_, err = s.docker.NetworkConnect(
		ctx,
		networkName,
		client.NetworkConnectOptions{
			Container: ProxyContainerName,
		},
	)

	return err
}

// Disconnect
func (s *SandboxManager) DisconnectProxyFromNetwork(
	ctx context.Context,
	networkName string,
) error {

	resp, err := s.docker.NetworkInspect(
		ctx,
		networkName,
		client.NetworkInspectOptions{},
	)

	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}
		return err
	}

	for _, c := range resp.Network.Containers {
		if c.Name == ProxyContainerName {
			_, err := s.docker.NetworkDisconnect(
				ctx,
				networkName,
				client.NetworkDisconnectOptions{
					Container: ProxyContainerName,
				},
			)
			return err
		}
	}

	return nil
}

func (s *SandboxManager) RemoveSandboxNetwork(
	ctx context.Context,
	networkName string,
) error {

	exists, err := s.InspectSandboxNetwork(ctx, networkName)
	if err != nil {
		return err
	}

	if !exists {
		return nil
	}

	_, err = s.docker.NetworkRemove(
		ctx,
		networkName,
		client.NetworkRemoveOptions{},
	)

	if errdefs.IsNotFound(err) {
		return nil
	}

	return err
}

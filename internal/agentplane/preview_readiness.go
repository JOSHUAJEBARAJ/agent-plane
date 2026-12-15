package agentplane

import (
	"context"
	"fmt"
	"time"
)

// WaitForContainerReady probes inside the preview container. Published ports
// belong to the Docker host, whose loopback is unavailable inside the API.
func (s *SandboxManager) WaitForContainerReady(ctx context.Context, containerID string) error {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		result, err := s.ExecuteCommand(ctx, containerID, []string{
			"python", "-c",
			`import urllib.request; r = urllib.request.urlopen("http://127.0.0.1:8080", timeout=2); assert r.status == 200`,
		})
		if err == nil && result.ExitCode == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("preview readiness check failed: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

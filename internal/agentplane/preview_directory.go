package agentplane

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

// This runs inside a read-only workspace helper, never on the API host.
const previewDirectoryScript = `import os, pathlib, sys
root = pathlib.Path(sys.argv[1]).resolve()
ignored = {"node_modules", ".git", ".venv", "venv", "__pycache__"}

def valid_index(directory):
    index = directory / "index.html"
    return not index.is_symlink() and index.is_file()

if valid_index(root):
    print(root)
    sys.exit(0)

matches = []
for directory, dirs, files in os.walk(root, followlinks=False):
    parent = pathlib.Path(directory)
    dirs[:] = sorted(d for d in dirs if d not in ignored and not (parent / d).is_symlink())
    if "index.html" in files and valid_index(parent):
        matches.append(parent)

if not matches:
    print("Preview unavailable: no index.html found in the workspace. Generate a static website first.", file=sys.stderr)
    sys.exit(2)
if len(matches) > 1:
    names = ", ".join(str(p.relative_to(root) / "index.html") for p in sorted(matches)[:10])
    print("Preview unavailable: multiple websites found (" + names + "). Keep one website or place its index.html at the workspace root.", file=sys.stderr)
    sys.exit(2)
print(matches[0])
`

type previewContentError struct{ message string }

func (e *previewContentError) Error() string { return e.message }

func (s *SandboxManager) FindPreviewDirectory(ctx context.Context, workspaceName string) (string, error) {
	id, err := s.CreateDownloadContainer(ctx, workspaceName)
	if err != nil {
		return "", err
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.RemoveSandbox(cleanupCtx, id); err != nil {
			log.Printf("Preview directory helper cleanup failed: %v", err)
		}
	}()
	if err := s.StartSandbox(ctx, id); err != nil {
		return "", err
	}
	result, err := s.ExecuteCommand(ctx, id, []string{"python", "-c", previewDirectoryScript, "/workspace"})
	if err != nil {
		return "", err
	}
	if result.ExitCode == 2 {
		return "", &previewContentError{message: strings.TrimSpace(result.Stderr)}
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("preview directory discovery failed: %s", result.Stderr)
	}
	directory := strings.TrimSuffix(result.Stdout, "\n")
	if directory != "/workspace" && !strings.HasPrefix(directory, "/workspace/") {
		return "", fmt.Errorf("preview directory is outside the workspace")
	}
	return directory, nil
}

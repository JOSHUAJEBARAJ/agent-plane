package agentplane

import (
	"context"
	"fmt"
	"log"
	"path"
	"strings"
	"time"
)

// This runs inside a read-only workspace helper, never on the API host.
const previewDirectoryScript = `import os, pathlib, sys
root = pathlib.Path(sys.argv[1]).resolve()
ignored = {
    "node_modules", ".git", ".venv", "venv", "__pycache__",
    ".local", ".cache", "site-packages", "dist-packages",
}

def valid_html(file):
    return not file.is_symlink() and file.is_file()

if valid_html(root / "index.html"):
    print(root / "index.html")
    sys.exit(0)

indexes, pages = [], []
for directory, dirs, files in os.walk(root, followlinks=False):
    parent = pathlib.Path(directory)
    dirs[:] = sorted(d for d in dirs if d not in ignored and not (parent / d).is_symlink())
    for name in sorted(files):
        file = parent / name
        if file.suffix.lower() in {".html", ".htm"} and valid_html(file):
            pages.append(file)
            if name == "index.html":
                indexes.append(file)

matches = indexes if indexes else pages
if not matches:
    print("Preview unavailable: no HTML files found in the workspace. Generate a static website first.", file=sys.stderr)
    sys.exit(2)
if len(matches) > 1:
    names = ", ".join(str(p.relative_to(root)) for p in sorted(matches)[:10])
    print("Preview unavailable: multiple HTML entry points found (" + names + "). Name the intended homepage index.html at the workspace root.", file=sys.stderr)
    sys.exit(2)
print(matches[0])
`

type previewContentError struct{ message string }

func (e *previewContentError) Error() string { return e.message }

type previewEntryPoint struct {
	Directory string
	Filename  string
}

func (s *SandboxManager) FindPreviewEntryPoint(ctx context.Context, workspaceName string) (previewEntryPoint, error) {
	id, err := s.CreateDownloadContainer(ctx, workspaceName)
	if err != nil {
		return previewEntryPoint{}, err
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.RemoveSandbox(cleanupCtx, id); err != nil {
			log.Printf("Preview directory helper cleanup failed: %v", err)
		}
	}()
	if err := s.StartSandbox(ctx, id); err != nil {
		return previewEntryPoint{}, err
	}
	result, err := s.ExecuteCommand(ctx, id, []string{"python", "-c", previewDirectoryScript, "/workspace"})
	if err != nil {
		return previewEntryPoint{}, err
	}
	if result.ExitCode == 2 {
		return previewEntryPoint{}, &previewContentError{message: strings.TrimSpace(result.Stderr)}
	}
	if result.ExitCode != 0 {
		return previewEntryPoint{}, fmt.Errorf("preview directory discovery failed: %s", result.Stderr)
	}
	file := strings.TrimSuffix(result.Stdout, "\n")
	if !strings.HasPrefix(file, "/workspace/") || path.Clean(file) != file {
		return previewEntryPoint{}, fmt.Errorf("preview entry point is outside the workspace")
	}
	return previewEntryPoint{Directory: path.Dir(file), Filename: path.Base(file)}, nil
}

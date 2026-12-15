package agentplane

import (
	"fmt"
	"path"
	"strings"
)

func ValidateWorkspacePath(filePath string) (string, error) {

	// check whether we are sending file name only or the whole path if we are senind the file name only like input.csv we will append the folder name
	if !path.IsAbs(filePath) {
		filePath = path.Join("/workspace", filePath)
	}

	cleanPath := path.Clean(filePath)

	if !strings.HasPrefix(cleanPath, "/workspace/") {
		return "", fmt.Errorf("path outside workspace")
	}

	return cleanPath, nil
}

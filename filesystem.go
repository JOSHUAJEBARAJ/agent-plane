package main

import (
	"fmt"
	"path"
	"strings"
)

func ValidateWorkspacePath(filePath string) (string, error) {
	if !path.IsAbs(filePath) {
		filePath = path.Join("/workspace", filePath)
	}

	cleanPath := path.Clean(filePath)

	if !strings.HasPrefix(cleanPath, "/workspace/") {
		return "", fmt.Errorf("path outside workspace")
	}

	return cleanPath, nil
}

package agentplane

func BuildToolRegistry(
	manager *SandboxManager,
	sandboxID string,
) map[string]RegisteredTool {

	registry := map[string]RegisteredTool{
		"get_current_time": {
			Definition: Tool{
				Type: "function",
				Function: Function{
					Name:        "get_current_time",
					Description: "Returns the current system time",
					Parameters: Parameters{
						Type:       "object",
						Properties: map[string]Property{},
						Required:   []string{},
					},
				},
			},
			Handler: getCurrentTime,
		},
		"add": {
			Definition: Tool{
				Type: "function",
				Function: Function{
					Name:        "add",
					Description: "Adds two integers",
					Parameters: Parameters{
						Type: "object",
						Properties: map[string]Property{
							"a": {
								Type:        "integer",
								Description: "First number",
							},
							"b": {
								Type:        "integer",
								Description: "Second number",
							},
						},
						Required: []string{"a", "b"},
					},
				},
			},
			Handler: add,
		},
	}

	// Sandbox tools

	registry["execute_command"] = RegisteredTool{
		Definition: Tool{
			Type: "function",
			Function: Function{
				Name:        "execute_command",
				Description: "Execute a command inside the sandbox",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"cmd": {
							Type:        "array",
							Description: "Command and its arguments",
							Items: &Property{
								Type: "string",
							},
						},
					},
					Required: []string{"cmd"},
				},
			},
		},
		Handler: NewExecuteCommandHandler(manager, sandboxID),
	}

	registry["write_file"] = RegisteredTool{
		Definition: Tool{
			Type: "function",
			Function: Function{
				Name:        "write_file",
				Description: "Write content to a file inside the sandbox",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"path": {
							Type:        "string",
							Description: "Absolute path of the file",
						},
						"content": {
							Type:        "string",
							Description: "Content to write to the file",
						},
					},
					Required: []string{"path", "content"},
				},
			},
		},
		Handler: NewWriteFileHandler(manager, sandboxID),
	}

	registry["read_file"] = RegisteredTool{
		Definition: Tool{
			Type: "function",
			Function: Function{
				Name:        "read_file",
				Description: "Read the contents of a file inside the sandbox",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"path": {
							Type:        "string",
							Description: "Absolute path of the file",
						},
					},
					Required: []string{"path"},
				},
			},
		},
		Handler: NewReadFileHandler(manager, sandboxID),
	}

	registry["list_files"] = RegisteredTool{
		Definition: Tool{
			Type: "function",
			Function: Function{
				Name:        "list_files",
				Description: "List files and directories inside the sandbox",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"path": {
							Type:        "string",
							Description: "Absolute directory path",
						},
					},
					Required: []string{"path"},
				},
			},
		},
		Handler: NewListFilesHandler(manager, sandboxID),
	}

	registry["start_background_command"] = RegisteredTool{
		Definition: Tool{
			Type: "function",
			Function: Function{
				Name:        "start_background_command",
				Description: "Start a long-running command inside the sandbox without waiting for it to finish",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"cmd": {
							Type:        "array",
							Description: "Command and its arguments",
							Items: &Property{
								Type: "string",
							},
						},
					},
					Required: []string{"cmd"},
				},
			},
		},
		Handler: NewStartBackgroundCommandHandler(manager, sandboxID),
	}

	registry["expose_port"] = RegisteredTool{
		Definition: Tool{
			Type: "function",
			Function: Function{
				Name:        "expose_port",
				Description: "Return the local preview URL for a server running on sandbox port 8080",
				Parameters: Parameters{
					Type:       "object",
					Properties: map[string]Property{},
					Required:   []string{},
				},
			},
		},
		Handler: NewExposePortHandler(manager, sandboxID),
	}

	registry["register_artifact"] = RegisteredTool{
		Definition: Tool{
			Type: "function",
			Function: Function{
				Name:        "register_artifact",
				Description: "Register a generated file inside /workspace as a deliverable for the user.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"path": {
							Type:        "string",
							Description: "Absolute path to the artifact inside /workspace",
						},
						"description": {
							Type:        "string",
							Description: "Description of the generated artifact",
						},
					},
					Required: []string{"path", "description"},
				},
			},
		},
		Handler: NewRegisterArtifactHandler(manager, sandboxID),
	}

	return registry
}

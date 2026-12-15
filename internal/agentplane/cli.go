package agentplane

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"go.temporal.io/sdk/client"
)

// Run dispatches the AgentPlane CLI, API server, and worker commands.
func Run() {
	InitLogger()
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		if err := RunWorker(); err != nil {
			fmt.Println("Worker error:", err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) > 2 && os.Args[1] == "submit" {

		args := os.Args[2:]

		var localPath string
		requiresUpload := false

		// Check for the optional --file argument
		if len(args) >= 3 && args[len(args)-2] == "--file" {
			localPath = args[len(args)-1]
			requiresUpload = true
			args = args[:len(args)-2]
		}

		prompt := strings.Join(args, " ")

		c, err := client.Dial(client.Options{HostPort: temporalAddress()})
		if err != nil {
			log.Fatal(err)
		}
		defer c.Close()

		ctx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Minute,
		)
		defer cancel()

		taskID := fmt.Sprintf("agent-%d", time.Now().UnixNano())

		workflowID, err := SubmitTask(
			ctx,
			c,
			taskID,
			prompt,
			requiresUpload,
			"",
			"",
			ExecutionMode(""),
		)

		if err != nil {
			log.Fatal(err)
		}

		fmt.Println("Task submitted:", workflowID)

		if requiresUpload {
			fmt.Println("Waiting for workspace...")

			workspaceName, err := WaitForWorkspace(
				ctx,
				c,
				workflowID,
			)
			if err != nil {
				log.Fatal(err)
			}

			dockerClient, err := NewClient()
			if err != nil {
				log.Fatal(err)
			}
			defer dockerClient.Close()

			manager := NewSandboxManager(dockerClient)

			uploadedPath, err := manager.UploadFile(
				ctx,
				workspaceName,
				localPath,
			)
			if err != nil {
				log.Fatal(err)
			}

			err = NotifyUploadComplete(
				ctx,
				c,
				workflowID,
				uploadedPath,
			)
			if err != nil {
				log.Fatal(err)
			}

			fmt.Println("File uploaded:", uploadedPath)
		}

		return
	}
	if len(os.Args) > 2 && os.Args[1] == "status" {
		c, err := client.Dial(client.Options{HostPort: temporalAddress()})
		if err != nil {
			fmt.Println("Temporal connection error:", err)
			return
		}
		defer c.Close()

		taskID := os.Args[2]

		state, err := GetAgentState(
			context.Background(),
			c,
			taskID,
		)

		if err != nil {
			fmt.Println("Query failed:", err)
			return
		}

		fmt.Println("Status:", state.Status)
		fmt.Println("Iteration:", state.Iteration)
		fmt.Println("Current tool:", state.CurrentTool)
		fmt.Println("Error:", state.Error)
		fmt.Println("Artifacts:", len(state.Artifacts))

		for _, artifact := range state.Artifacts {
			fmt.Printf(
				"  Name: %s\n  Path: %s\n  Size: %d bytes\n  Description: %s\n\n",
				artifact.Name,
				artifact.Path,
				artifact.Size,
				artifact.Description,
			)
		}

		return
	}

	// add signal
	if len(os.Args) > 3 && os.Args[1] == "signal" {
		c, err := client.Dial(client.Options{HostPort: temporalAddress()})
		if err != nil {
			fmt.Println("Temporal connection error:", err)
			return
		}
		defer c.Close()

		taskID := os.Args[2]
		instruction := strings.Join(os.Args[3:], " ")

		err = SendInstruction(
			context.Background(),
			c,
			taskID,
			instruction,
		)

		if err != nil {
			fmt.Println("Signal failed:", err)
			return
		}

		fmt.Println("Instruction submitted successfully")
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "cancel" {
		c, err := client.Dial(client.Options{HostPort: temporalAddress()})
		if err != nil {
			fmt.Println("Temporal connection error:", err)
			return
		}
		defer c.Close()

		taskID := os.Args[2]

		err = CancelTask(
			context.Background(),
			c,
			taskID,
		)

		if err != nil {
			fmt.Println("Cancellation failed:", err)
			return
		}

		fmt.Println("Cancellation requested successfully")
		return
	}

	// add download capabilities

	if len(os.Args) > 1 && os.Args[1] == "download" {
		if len(os.Args) < 4 || len(os.Args) > 5 {
			log.Fatal("Usage: download <workflow-id> <artifact-path> [destination]")
		}

		taskID := os.Args[2]
		artifactPath := os.Args[3]

		// get the workspsace name

		c, err := client.Dial(client.Options{HostPort: temporalAddress()})
		if err != nil {
			log.Fatal(err)
		}
		defer c.Close()

		ctx := context.Background()

		state, err := GetAgentState(ctx, c, taskID)
		if err != nil {
			log.Fatal(err)
		}
		// check wehther the artifacts is there or not
		artifact, found := state.FindArtifact(artifactPath)

		if !found {
			log.Fatal("Artifact not found")
		}

		// check whether the user gave the destiona or not

		destination := artifact.Name

		if len(os.Args) == 5 {
			destination = os.Args[4]
		}

		// create the sandnbox manager

		dockerClient, err := NewClient()
		if err != nil {
			log.Fatal(err)
		}
		defer dockerClient.Close()

		manager := NewSandboxManager(dockerClient)

		err = manager.DownloadArtifact(ctx, state.WorkspaceName, artifact, destination)
		if err != nil {
			log.Fatal(err)
		}

		fmt.Println("Artifact saved to:", destination)

		return

	}

	// preview
	if len(os.Args) == 3 && os.Args[1] == "preview" {

		taskID := os.Args[2]

		ctx, cancel := context.WithTimeout(
			context.Background(),
			30*time.Second,
		)
		defer cancel()

		c, err := client.Dial(client.Options{HostPort: temporalAddress()})
		if err != nil {
			log.Fatal(err)
		}
		defer c.Close()

		state, err := GetAgentState(ctx, c, taskID)
		if err != nil {
			log.Fatal(err)
		}

		if state.Status != StatusCompleted {
			log.Fatal("Agent must complete before starting preview")
		}

		dockerClient, err := NewClient()
		if err != nil {
			log.Fatal(err)
		}
		defer dockerClient.Close()

		manager := NewSandboxManager(dockerClient)

		previewURL, err := manager.StartPreview(
			ctx,
			state.WorkspaceName,
		)
		if err != nil {
			log.Fatal(err)
		}

		fmt.Println("Preview URL:", previewURL)

		return
	}

	// stop the container
	if len(os.Args) == 3 && os.Args[1] == "stop-preview" {

		taskID := os.Args[2]

		ctx, cancel := context.WithTimeout(
			context.Background(),
			30*time.Second,
		)
		defer cancel()

		c, err := client.Dial(client.Options{HostPort: temporalAddress()})
		if err != nil {
			log.Fatal(err)
		}
		defer c.Close()

		state, err := GetAgentState(ctx, c, taskID)
		if err != nil {
			log.Fatal(err)
		}

		dockerClient, err := NewClient()
		if err != nil {
			log.Fatal(err)
		}
		defer dockerClient.Close()

		manager := NewSandboxManager(dockerClient)

		err = manager.StopPreview(
			ctx,
			state.WorkspaceName,
		)

		if err != nil {
			log.Fatal(err)
		}

		fmt.Println("Preview stopped")

		return
	}

	// clean up

	if len(os.Args) >= 2 && os.Args[1] == "cleanup" {

		ctx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Minute,
		)
		defer cancel()

		c, err := client.Dial(client.Options{HostPort: temporalAddress()})
		if err != nil {
			log.Fatal(err)
		}
		defer c.Close()

		dockerClient, err := NewClient()
		if err != nil {
			log.Fatal(err)
		}

		manager := &SandboxManager{
			docker: dockerClient,
		}

		err = CleanupExpiredWorkspaces(
			ctx,
			c,
			manager,
			// 1*time.Minute,
			7*24*time.Hour,
		)

		if err != nil {
			log.Fatal(err)
		}

		fmt.Println("Cleanup scan finished")
		return
	}

	// server

	if len(os.Args) >= 2 && os.Args[1] == "server" {
		if err := RunServer(); err != nil {
			log.Fatal(err)
		}
		return
	}

	baseURL := os.Getenv("LLM_BASE_URL")
	apiKey := os.Getenv("LLM_API_KEY")
	model := os.Getenv("LLM_MODEL")

	if baseURL == "" || apiKey == "" || model == "" {
		fmt.Println("Missing required LLM configuration")
		os.Exit(1)
	}

	if len(os.Args) < 2 {
		fmt.Println("Usage: agent-plane <prompt>")
		os.Exit(1)
	}

	prompt := strings.Join(os.Args[1:], " ")

	// creating the sandbox
	cli, err := NewClient()
	if err != nil {
		fmt.Println("Docker error:", err)
		return
	}
	defer cli.Close()

	manager := NewSandboxManager(cli)

	ctx := context.Background()
	// for now update with the delated
	sandboxID, err := manager.ProvisionSandbox(ctx, "agent-sandbox", "", "")
	if err != nil {
		fmt.Println("Sandbox error:", err)
		return
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cancel()

		if err := manager.RemoveSandbox(cleanupCtx, sandboxID); err != nil {
			fmt.Println("Cleanup error:", err)
		}
	}()

	fmt.Println("Sandbox created:", sandboxID)

	// Register available tools
	registry := BuildToolRegistry(manager, sandboxID)
	// Extract tool definitions from the registry

	tools := []Tool{}

	for _, registeredTool := range registry {
		tools = append(tools, registeredTool.Definition)
	}

	// Initialize conversation

	messages := []Message{
		{
			Role:    "user",
			Content: prompt,
		},
	}

	// Agent execution loop

	maxIterations := 10

	for i := 0; i < maxIterations; i++ {
		fmt.Printf("Agent iteration: %d\n", i+1)

		response, err := chat(
			ctx, // dummy for now
			baseURL,
			apiKey,
			model,
			messages,
			tools,
		)

		if err != nil {
			fmt.Println("Error:", err)
			return
		}

		// Store assistant response

		messages = append(messages, response.Message)

		// Check termination condition

		if len(response.Message.ToolCalls) == 0 {
			fmt.Println("Final response:", response.Message.Content)
			return
		}

		// Execute requested tools

		for _, toolCall := range response.Message.ToolCalls {
			var result string

			registeredTool, exists := registry[toolCall.Function.Name]
			ctx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)
			defer cancel()
			if !exists {
				result = "Error: unknown tool"
			} else {
				output, err := registeredTool.Handler(
					ctx,
					toolCall.Function.Arguments,
				)

				if err != nil {
					result = "Error: " + err.Error()
				} else {
					result = output
				}
			}

			fmt.Println("Tool:", toolCall.Function.Name)
			fmt.Println("Result:", result)

			// Append tool result

			messages = append(messages, Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: toolCall.ID,
			})
		}
	}

	fmt.Println("Agent stopped: maximum iterations reached")
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Message and LLM API structs

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []Tool    `json:"tools,omitempty"`
}

type ChatResponse struct {
	ID      string   `json:"id"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
}

type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

// Tool definition structs

type Tool struct {
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

type Function struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Parameters  Parameters `json:"parameters"`
}

type Parameters struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties"`
	Required   []string            `json:"required"`
}

type Property struct {
	Type        string    `json:"type"`
	Description string    `json:"description,omitempty"`
	Items       *Property `json:"items,omitempty"`
}

// Tool call structs

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Tool registry

type ToolHandler func(ctx context.Context, arguments string) (string, error)

type RegisteredTool struct {
	Definition Tool
	Handler    ToolHandler
}

// Tool implementation

func getCurrentTime(ctx context.Context, arguments string) (string, error) {
	return time.Now().Format(time.RFC3339), nil
}

type AddArguments struct {
	A *int `json:"a"`
	B *int `json:"b"`
}

func add(ctx context.Context, arguments string) (string, error) {
	var args AddArguments
	err := json.Unmarshal([]byte(arguments), &args)
	if err != nil {
		return "", err
	}
	if args.A == nil || args.B == nil {
		return "", fmt.Errorf("both a and b are required")
	}

	result := *args.A + *args.B

	return fmt.Sprintf("%d", result), nil

}

// LLM API client

func chat(
	baseURL string,
	apiKey string,
	model string,
	messages []Message,
	tools []Tool,
) (Message, error) {

	chatReq := ChatRequest{
		Model:    model,
		Messages: messages,
		Tools:    tools,
	}

	data, err := json.Marshal(chatReq)
	if err != nil {
		return Message{}, err
	}

	endpoint := strings.TrimRight(baseURL, "/") +
		"/chat/completions"

	req, err := http.NewRequest(
		"POST",
		endpoint,
		bytes.NewReader(data),
	)
	if err != nil {
		return Message{}, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return Message{}, err
		}

		return Message{}, fmt.Errorf(
			"LLM API returned status %d: %s",
			resp.StatusCode,
			string(body),
		)
	}

	var chatResponse ChatResponse

	err = json.NewDecoder(resp.Body).Decode(&chatResponse)
	if err != nil {
		return Message{}, err
	}

	if len(chatResponse.Choices) == 0 {
		return Message{}, fmt.Errorf("LLM returned no choices")
	}

	return chatResponse.Choices[0].Message, nil
}

func main() {

	if len(os.Args) > 1 && os.Args[1] == "worker" {
		if err := RunWorker(); err != nil {
			fmt.Println("Worker error:", err)
			os.Exit(1)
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

	sandboxID, err := manager.ProvisionSandbox(ctx, "agent-sandbox")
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

	// Adding the new tool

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

		messages = append(messages, response)

		// Check termination condition

		if len(response.ToolCalls) == 0 {
			fmt.Println("Final response:", response.Content)
			return
		}

		// Execute requested tools

		for _, toolCall := range response.ToolCalls {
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

package agentplane

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	ID      string     `json:"id"`
	Model   string     `json:"model"`
	Choices []Choice   `json:"choices"`
	Usage   TokenUsage `json:"usage"`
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

// Token Usage

type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type LLMResult struct {
	Message Message    `json:"message"`
	Usage   TokenUsage `json:"usage"`
}

// LLM API client

func chat(
	ctx context.Context,
	baseURL string,
	apiKey string,
	model string,
	messages []Message,
	tools []Tool,
) (LLMResult, error) {

	chatReq := ChatRequest{
		Model:    model,
		Messages: messages,
		Tools:    tools,
	}

	data, err := json.Marshal(chatReq)
	if err != nil {
		return LLMResult{}, err
	}

	endpoint := strings.TrimRight(baseURL, "/") +
		"/chat/completions"

	req, err := http.NewRequestWithContext(
		ctx,
		"POST",
		endpoint,
		bytes.NewReader(data),
	)
	if err != nil {
		return LLMResult{}, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{
		Timeout: 120 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return LLMResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return LLMResult{}, err
		}

		return LLMResult{}, fmt.Errorf(
			"LLM API returned status %d: %s",
			resp.StatusCode,
			string(body),
		)
	}

	var chatResponse ChatResponse

	err = json.NewDecoder(resp.Body).Decode(&chatResponse)
	if err != nil {
		return LLMResult{}, err
	}

	if len(chatResponse.Choices) == 0 {
		return LLMResult{}, fmt.Errorf("LLM returned no choices")
	}

	// return the message

	return LLMResult{
		Message: chatResponse.Choices[0].Message,
		Usage:   chatResponse.Usage,
	}, nil
}

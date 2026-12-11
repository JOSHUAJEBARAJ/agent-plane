package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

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
	Type        string `json:"type"`
	Description string `json:"description"`
}
type ChatResponse struct {
	Id      string   `json:"id"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
}

type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

func getCurrentTime() string {
	return time.Now().Format(time.RFC3339)
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

func chat(
	baseURL string,
	apiKey string,
	model string,
	message []Message,
	tools []Tool,
) (Message, error) {
	// 1. Construct ChatRequest
	chatReq := ChatRequest{
		Model:    model,
		Messages: message,
		Tools:    tools,
	}

	// 2. Marshal into JSON

	data, err := json.Marshal(chatReq)
	if err != nil {
		return Message{}, err
	}

	// 3. Construct HTTP POST request
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(data))
	if err != nil {
		return Message{}, err
	}

	// 4. Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	// 5. Send HTTP request
	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()

	// 6. Validate status code
	if resp.StatusCode != http.StatusOK {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return Message{}, fmt.Errorf("read error response: %w", err)
		}
		return Message{}, fmt.Errorf(
			"LLM API returned statuscode : %d and status: %s",
			resp.StatusCode, string(body),
		)
	}

	// 7. Decode response

	var chatResponse ChatResponse
	err = json.NewDecoder(resp.Body).Decode(&chatResponse)
	if err != nil {
		return Message{}, err
	}

	// 8. Validate choices
	if len(chatResponse.Choices) == 0 {
		return Message{}, fmt.Errorf("LLM returned no choices")
	}

	return chatResponse.Choices[0].Message, nil

	// 9. Return generated content
}

func main() {
	baseURL := os.Getenv("LLM_BASE_URL")
	apiKey := os.Getenv("LLM_API_KEY")
	model := os.Getenv("LLM_MODEL")
	tools := []Tool{
		{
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
	}

	if baseURL == "" || apiKey == "" || model == "" {
		fmt.Println("Missing required LLM configuration")
		os.Exit(1)
	}
	messages := []Message{
		{
			Role:    "user",
			Content: "What is the current time?",
		},
	}
	response, err := chat(baseURL, apiKey, model, messages, tools)
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	if len(response.ToolCalls) == 0 {
		fmt.Println(response.Content)
		return
	}

	// Append the assistant's tool request
	messages = append(messages, response)

	// Execute requested tools
	for _, toolCall := range response.ToolCalls {
		var result string

		switch toolCall.Function.Name {
		case "get_current_time":
			result = getCurrentTime()
		default:
			result = "Error: unknown tool"
		}

		messages = append(messages, Message{
			Role:       "tool",
			Content:    result,
			ToolCallID: toolCall.ID,
		})
	}

	// Send updated conversation history
	response, err = chat(baseURL, apiKey, model, messages, tools)
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println("Final response:", response.Content)
}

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
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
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

func chat(
	baseURL string,
	apiKey string,
	model string,
	message []Message,
) (string, error) {
	// 1. Construct ChatRequest
	chatReq := ChatRequest{
		Model:    model,
		Messages: message,
	}

	// 2. Marshal into JSON

	data, err := json.Marshal(chatReq)
	if err != nil {
		return "", err
	}

	// 3. Construct HTTP POST request
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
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
		return "", err
	}
	defer resp.Body.Close()

	// 6. Validate status code
	if resp.StatusCode != http.StatusOK {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return "", fmt.Errorf("read error response: %w", err)
		}
		return "", fmt.Errorf(
			"LLM API returned statuscode : %d and status: %s",
			resp.StatusCode, string(body),
		)
	}

	// 7. Decode response

	var chatResponse ChatResponse
	err = json.NewDecoder(resp.Body).Decode(&chatResponse)
	if err != nil {
		return "", err
	}

	// 8. Validate choices
	if len(chatResponse.Choices) == 0 {
		return "", fmt.Errorf("LLM returned no choices")
	}

	return chatResponse.Choices[0].Message.Content, nil

	// 9. Return generated content
}

func main() {
	baseURL := os.Getenv("LLM_BASE_URL")
	apiKey := os.Getenv("LLM_API_KEY")
	model := os.Getenv("LLM_MODEL")

	if baseURL == "" || apiKey == "" || model == "" {
		fmt.Println("Missing required LLM configuration")
		os.Exit(1)
	}
	messages := []Message{
		{
			Role:    "user",
			Content: "My name is Joshua",
		},
	}

	response, err := chat(
		baseURL,
		apiKey,
		model,
		messages,
	)

	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println(response)
	messages = append(messages, Message{
		Role:    "assistant",
		Content: response,
	})

	// Add the next user question
	messages = append(messages, Message{
		Role:    "user",
		Content: "What is my name?",
	})

	// Make the second LLM call
	response, err = chat(baseURL, apiKey, model, messages)
	if err != nil {
		fmt.Println("Error:", err)
		return
	}
	fmt.Println(response)

}

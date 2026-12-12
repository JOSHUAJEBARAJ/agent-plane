package main

type AgentStatus string

const (
	StatusPending      AgentStatus = "PENDING"
	StatusProvisioning AgentStatus = "PROVISIONING"
	StatusRunning      AgentStatus = "RUNNING"
	StatusCleaningUp   AgentStatus = "CLEANING_UP"
	StatusCompleted    AgentStatus = "COMPLETED"
	StatusFailed       AgentStatus = "FAILED"
	StatusCancelled    AgentStatus = "CANCELLED"
)

type AgentState struct {
	Status      AgentStatus `json:"status"`
	Iteration   int         `json:"iteration"`
	CurrentTool string      `json:"current_tool"`
	Error       string      `json:"error,omitempty"`
	TotalTokens int         `json:"total_tokens"`
}

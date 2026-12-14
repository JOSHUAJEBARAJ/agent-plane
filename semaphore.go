package main

const SemaphoreWorkflowID = "agentplane-semaphore"

type PermitRequest struct {
	WorkflowID string
	RunID      string
}

type SemaphoreState struct {
	Capacity int
	Holders  map[string]PermitRequest
	Queue    []PermitRequest
}

func (r PermitRequest) Key() string {
	return r.WorkflowID + ":" + r.RunID
}

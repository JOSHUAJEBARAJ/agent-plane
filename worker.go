package main

import (
	"log"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

func RunWorker() error {

	c, err := client.Dial(client.Options{})
	if err != nil {
		return err
	}
	defer c.Close()

	w := worker.New(c, "agent-queue", worker.Options{MaxConcurrentActivityExecutionSize: 5,
		MaxConcurrentWorkflowTaskExecutionSize: 5})

	w.RegisterWorkflow(AgentWorkflow)
	w.RegisterActivity(ProvisionSandboxActivity)
	// w.RegisterActivity(ExecuteCommandActivity)
	w.RegisterActivity(ExecuteToolActivity)
	w.RegisterActivity(CallLLMActivity)
	w.RegisterActivity(GetToolsActivity)
	w.RegisterActivity(CleanupSandboxActivity)

	log.Println("AgentPlane worker started")

	return w.Run(worker.InterruptCh())
}

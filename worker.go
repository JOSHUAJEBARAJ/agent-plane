package main

import (
	"fmt"
	"log/slog"

	"go.temporal.io/sdk/client"
	temporallog "go.temporal.io/sdk/log"
	"go.temporal.io/sdk/worker"
)

func RunWorker() error {

	// add the metrics

	metricsHandler, closer, err := NewWorkerMetricsHandler()
	if err != nil {
		return fmt.Errorf("failed to initialize metrics: %w", err)
	}

	defer closer.Close()

	c, err := client.Dial(client.Options{
		HostPort:       "localhost:7233",
		Logger:         temporallog.NewStructuredLogger(slog.Default()),
		MetricsHandler: metricsHandler,
	})
	if err != nil {
		return fmt.Errorf("failed to connect to Temporal: %w", err)
	}
	defer c.Close()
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

	slog.Info("AgentPlane worker started",
		"task_queue", "agent-queue",
	)

	return w.Run(worker.InterruptCh())
}

package agentplane

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/interceptor"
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

	// tracking
	provider, err := InitTracing(
		context.Background(),
		"agentplane-worker",
	)

	if err != nil {
		return fmt.Errorf("failed to initialize tracing: %w", err)
	}

	defer func() {
		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := provider.Shutdown(shutdownCtx); err != nil {
			slog.Error("Failed to shut down tracing", "error", err)
		}
	}()

	tracingInterceptor, err := NewTemporalTracingInterceptor()

	if err != nil {
		return fmt.Errorf("failed to create tracing interceptor: %w", err)
	}

	c, err := client.Dial(client.Options{
		HostPort:       temporalAddress(),
		Logger:         temporallog.NewStructuredLogger(slog.Default()),
		MetricsHandler: metricsHandler,

		Interceptors: []interceptor.ClientInterceptor{
			tracingInterceptor,
		},
	})
	if err != nil {
		return fmt.Errorf("failed to connect to Temporal: %w", err)
	}
	defer c.Close()
	err = StartSemaphore(context.Background(), c, 2)

	if err != nil {
		return err
	}

	w := worker.New(c, "agent-queue", worker.Options{MaxConcurrentActivityExecutionSize: 5,
		MaxConcurrentWorkflowTaskExecutionSize: 5})

	w.RegisterWorkflow(AgentWorkflow)
	w.RegisterWorkflow(SemaphoreWorkflow)
	w.RegisterActivity(ProvisionSandboxActivity)
	// w.RegisterActivity(ExecuteCommandActivity)
	w.RegisterActivity(ExecuteToolActivity)
	w.RegisterActivity(CallLLMActivity)
	w.RegisterActivity(GetToolsActivity)
	w.RegisterActivity(CleanupSandboxActivity)

	slog.Info("AgentPlane worker started",
		"task_queue", "agent-queue",
	)

	reconcileCtx, cancel := context.WithCancel(
		context.Background(),
	)

	reconcilerDone := make(chan struct{})

	go func() {
		defer close(reconcilerDone)
		RunReconciler(reconcileCtx, c)
	}()

	defer func() {
		cancel()
		<-reconcilerDone
	}()

	return w.Run(worker.InterruptCh())
}

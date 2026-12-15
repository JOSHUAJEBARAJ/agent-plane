package agentplane

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"

	"github.com/uber-go/tally/v4"
	tallyprom "github.com/uber-go/tally/v4/prometheus"
	temporaltally "go.temporal.io/sdk/contrib/tally"
)

func NewWorkerMetricsHandler() (client.MetricsHandler, io.Closer, error) {
	config := tallyprom.Configuration{
		ListenAddress: envOrDefault("AGENTPLANE_WORKER_METRICS_ADDR", "127.0.0.1:9091"),
		HandlerPath:   "/metrics",
		TimerType:     "histogram",
	}

	reporter, err := config.NewReporter(
		tallyprom.ConfigurationOptions{},
	)

	if err != nil {
		return nil, nil, err
	}

	scope, closer := tally.NewRootScope(
		tally.ScopeOptions{
			CachedReporter: reporter,
			Separator:      "_",
		},
		time.Second,
	)

	handler := temporaltally.NewMetricsHandler(scope)

	return handler, closer, nil
}

var TasksSubmitted = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "agentplane_tasks_submitted_total",
		Help: "Total number of successfully submitted tasks",
	},
)

var HTTPRequestsTotal = prometheus.NewCounterVec(
	prometheus.CounterOpts{
		Name: "agentplane_http_requests_total",
		Help: "Total number of HTTP requests",
	},
	[]string{"method", "status"},
)

var HTTPRequestDuration = prometheus.NewHistogramVec(
	prometheus.HistogramOpts{
		Name: "agentplane_http_request_duration_seconds",
		Help: "Duration of HTTP requests in seconds",
		Buckets: []float64{
			0.005, 0.01, 0.025, 0.05,
			0.1, 0.25, 0.5, 1, 2.5, 5, 10,
		},
	},
	[]string{"method", "status"},
)

var ActiveAgents = prometheus.NewGauge(
	prometheus.GaugeOpts{
		Name: "agentplane_active_agents",
		Help: "Current number of open agent workflows",
	},
)

func UpdateActiveAgents(ctx context.Context, c client.Client) {
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	response, err := c.CountWorkflow(
		queryCtx,
		&workflowservice.CountWorkflowExecutionsRequest{
			Namespace: "default",
			Query:     `WorkflowType = 'AgentWorkflow' AND ExecutionStatus = 'Running'`,
		},
	)

	if err != nil {
		slog.Error("Failed to count active agents", "error", err)
		return
	}

	ActiveAgents.Set(float64(response.Count))
}

func InitMetrics() {
	prometheus.MustRegister(TasksSubmitted, HTTPRequestsTotal, HTTPRequestDuration, ActiveAgents)
}

// poll every 15 sec
func PollActiveAgents(ctx context.Context, c client.Client) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	UpdateActiveAgents(ctx, c)

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			UpdateActiveAgents(ctx, c)
		}
	}
}

package main

import "github.com/prometheus/client_golang/prometheus"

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

func InitMetrics() {
	prometheus.MustRegister(TasksSubmitted, HTTPRequestsTotal, HTTPRequestDuration)
}

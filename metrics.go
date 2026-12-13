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

func InitMetrics() {
	prometheus.MustRegister(TasksSubmitted, HTTPRequestsTotal)
}

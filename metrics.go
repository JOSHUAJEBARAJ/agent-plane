package main

import "github.com/prometheus/client_golang/prometheus"

var TasksSubmitted = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "agentplane_tasks_submitted_total",
		Help: "Total number of successfully submitted tasks",
	},
)

func InitMetrics() {
	prometheus.MustRegister(TasksSubmitted)
}

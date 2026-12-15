package agentplane

import "os"

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func temporalAddress() string {
	return envOrDefault("TEMPORAL_ADDRESS", "localhost:7233")
}

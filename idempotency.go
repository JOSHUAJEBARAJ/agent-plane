package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/google/uuid"
)

func GenerateTaskID(idempotencyKey string) string {
	if idempotencyKey == "" {
		return "agent-" + uuid.NewString()
	}

	hash := sha256.Sum256([]byte(idempotencyKey))

	return "agent-" + hex.EncodeToString(hash[:])
}

// genertate the request fingerprint

func GenerateRequestFingerprint(req SubmitTaskRequest) (string, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(payload)

	return hex.EncodeToString(hash[:]), nil
}

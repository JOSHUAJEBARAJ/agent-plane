package main

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/google/uuid"
)

func GenerateTaskID(idempotencyKey string) string {
	if idempotencyKey == "" {
		return "agent-" + uuid.NewString()
	}

	hash := sha256.Sum256([]byte(idempotencyKey))

	return "agent-" + hex.EncodeToString(hash[:])
}

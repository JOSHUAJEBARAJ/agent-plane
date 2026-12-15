package agentplane

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"strings"
)

type authContextKey string

const userIDKey authContextKey = "user_id"

func GetUserID(ctx context.Context) (string, bool) {
	userID, ok := ctx.Value(userIDKey).(string)
	return userID, ok
}

func LoadAPIKeys() (map[string][32]byte, error) {
	// user name and api key sha
	keys := make(map[string][32]byte)

	// seen hashes
	seenHashes := make(map[[32]byte]bool)

	raw := os.Getenv("AGENTPLANE_API_KEYS")

	if raw == "" {
		return nil, fmt.Errorf("API keys not configured")
	}

	for _, entry := range strings.Split(raw, ",") {
		userID, apiKey, ok := strings.Cut(entry, ":")

		if !ok || userID == "" || apiKey == "" {
			return nil, fmt.Errorf("invalid API key configuration")
		}

		if _, exists := keys[userID]; exists {
			return nil, fmt.Errorf("duplicate user ID")
		}
		hash := sha256.Sum256([]byte(apiKey))

		if seenHashes[hash] {
			return nil, fmt.Errorf("duplicate API key")
		}

		seenHashes[hash] = true

		keys[userID] = sha256.Sum256([]byte(apiKey))
	}

	return keys, nil
}

func AuthenticateAPIKey(
	apiKey string,
	keys map[string][32]byte,
) (string, bool) {

	providedHash := sha256.Sum256([]byte(apiKey))

	for userID, storedHash := range keys {
		// to prevent the TIMING Attack
		if subtle.ConstantTimeCompare(
			providedHash[:],
			storedHash[:],
		) == 1 {
			return userID, true
		}
	}

	return "", false
}

func AuthMiddleware(
	keys map[string][32]byte,
	next http.Handler,
) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		// skip the heatlz and metrics endpoint
		if r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}

		header := r.Header.Get("Authorization")

		scheme, apiKey, ok := strings.Cut(header, " ")

		if !ok || !strings.EqualFold(scheme, "Bearer") || apiKey == "" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		userID, valid := AuthenticateAPIKey(apiKey, keys)

		if !valid {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), userIDKey, userID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

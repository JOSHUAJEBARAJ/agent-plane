package agentplane

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

type LoggingResponseWriter struct {
	http.ResponseWriter
	StatusCode  int
	WroteHeader bool
}

func (w *LoggingResponseWriter) WriteHeader(statusCode int) {
	if w.WroteHeader {
		return
	}
	w.StatusCode = statusCode
	w.WroteHeader = true
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *LoggingResponseWriter) Write(data []byte) (int, error) {
	if !w.WroteHeader {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(data)
}

type contextKey string

const requestIDKey contextKey = "request_id"

func GetRequestID(ctx context.Context) string {
	requestID, ok := ctx.Value(requestIDKey).(string)

	if !ok {
		return ""
	}

	return requestID
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := uuid.NewString()

		// create the context

		ctx := context.WithValue(
			r.Context(),
			requestIDKey,
			requestID,
		)

		r = r.WithContext(ctx)

		w.Header().Set("X-Request-ID", requestID)
		writer := &LoggingResponseWriter{
			ResponseWriter: w,
			StatusCode:     http.StatusOK,
		}

		next.ServeHTTP(writer, r)
		duration := time.Since(start)
		HTTPRequestsTotal.WithLabelValues(
			r.Method,
			strconv.Itoa(writer.StatusCode),
		).Inc()

		HTTPRequestDuration.WithLabelValues(
			r.Method,
			strconv.Itoa(writer.StatusCode),
		).Observe(duration.Seconds())

		slog.Info("HTTP request completed",
			"request_id", requestID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", writer.StatusCode,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

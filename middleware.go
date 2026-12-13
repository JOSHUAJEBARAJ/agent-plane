package main

import (
	"log/slog"
	"net/http"
	"time"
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
	w.WriteHeader(statusCode)
}

func (w *LoggingResponseWriter) Write(data []byte) (int, error) {
	if !w.WroteHeader {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(data)
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		writer := &LoggingResponseWriter{
			ResponseWriter: w,
			StatusCode:     http.StatusOK,
		}

		next.ServeHTTP(writer, r)

		slog.Info("HTTP request completed",
			"method", r.Method,
			"path", r.URL.Path,
			"status", writer.StatusCode,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

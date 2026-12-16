package agentplane

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/interceptor"
)

type APIServer struct {
	temporalClient client.Client
}

// definve the request and response

type SubmitTaskRequest struct {
	Prompt         string        `json:"prompt"`
	RequiresUpload bool          `json:"requires_upload"`
	Mode           ExecutionMode `json:"mode"`
}

type SubmitTaskResponse struct {
	TaskID string `json:"task_id"`
	Status string `json:"status"`
}

type InstructionRequest struct {
	Instruction string `json:"instruction"`
}

// helper function

type TrackingWriter struct {
	http.ResponseWriter
	Started bool
}

func (tw *TrackingWriter) Write(p []byte) (int, error) {
	tw.Started = true

	return tw.ResponseWriter.Write(p)
}

// eror handling
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return e.Message
}

func HandleDecodeError(err error) error {
	var maxBytesErr *http.MaxBytesError

	if errors.As(err, &maxBytesErr) {
		return &APIError{
			StatusCode: http.StatusRequestEntityTooLarge,
			Message:    "Request body too large",
		}
	}

	return &APIError{
		StatusCode: http.StatusBadRequest,
		Message:    "Invalid JSON",
	}
}

func DecodeJSON(
	w http.ResponseWriter,
	r *http.Request,
	destination any,
) error {

	mediaType, _, err := mime.ParseMediaType(
		r.Header.Get("Content-Type"),
	)

	if err != nil || mediaType != "application/json" {
		return &APIError{
			StatusCode: http.StatusUnsupportedMediaType,
			Message:    "Content-Type must be application/json",
		}
	}

	const maxRequestSize = 64 * 1024

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestSize)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return HandleDecodeError(err)
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err != nil {
			return HandleDecodeError(err)
		}

		return &APIError{
			StatusCode: http.StatusBadRequest,
			Message:    "Request must contain a single JSON object",
		}
	}

	return nil
}

// map the error

func MapTemporalError(err error) error {
	var notFound *serviceerror.NotFound

	if errors.As(err, &notFound) {
		return &APIError{
			StatusCode: http.StatusNotFound,
			Message:    "Task not found",
		}
	}

	var unavailable *serviceerror.Unavailable

	if errors.As(err, &unavailable) {
		return &APIError{
			StatusCode: http.StatusServiceUnavailable,
			Message:    "Temporal service unavailable",
		}
	}

	var deadlineExceeded *serviceerror.DeadlineExceeded

	if errors.As(err, &deadlineExceeded) ||
		errors.Is(err, context.DeadlineExceeded) {
		return &APIError{
			StatusCode: http.StatusGatewayTimeout,
			Message:    "Temporal request timed out",
		}
	}

	return err
}

// write the error to the HTTP request
func WriteAPIError(w http.ResponseWriter, err error) {
	var apiErr *APIError

	if errors.As(err, &apiErr) {
		http.Error(w, apiErr.Message, apiErr.StatusCode)
		return
	}

	log.Printf("Unexpected API error: %v", err)

	http.Error(w, "Internal server error",
		http.StatusInternalServerError)
}

func (api *APIServer) HandleInstruction(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")

	var req InstructionRequest

	if err := DecodeJSON(w, r, &req); err != nil {
		WriteAPIError(w, err)
		return
	}

	if strings.TrimSpace(req.Instruction) == "" {
		http.Error(w, "Instruction is required", 400)
		return
	}

	if len(req.Instruction) > 16000 {
		http.Error(w, "Instruction is too long", 400)
		return
	}
	err := SendInstruction(
		r.Context(),
		api.temporalClient,
		taskID,
		req.Instruction,
	)

	if err != nil {
		WriteAPIError(w, MapTemporalError(err))
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func (api *APIServer) HandleHealth(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "OK")
}

// submit task

func (api *APIServer) HandleSubmitTask(
	w http.ResponseWriter,
	r *http.Request,
) {

	// check the data type

	var req SubmitTaskRequest

	if err := DecodeJSON(w, r, &req); err != nil {
		WriteAPIError(w, err)
		return
	}

	// check wehether the mode is valid
	if req.Mode == "" {
		req.Mode = ModeBuilder
	}

	if req.Mode != ModeReadOnly && req.Mode != ModeBuilder {
		http.Error(w, "Invalid execution mode", http.StatusBadRequest)
		return
	}
	// check the lenght
	const maxPromptLength = 16000

	if len(req.Prompt) > maxPromptLength {
		http.Error(w, "Prompt is too long",
			http.StatusBadRequest)
		return
	}

	// send the request to the pass
	// taskID := fmt.Sprintf("agent-%d", time.Now().UnixNano())

	// retrive the authenticated user

	ownerID, ok := GetUserID(r.Context())

	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")

	taskID := GenerateTaskID(ownerID, idempotencyKey)

	// generate the request fingerprint
	fingerprint, err := GenerateRequestFingerprint(req)
	if err != nil {
		WriteAPIError(w, err)
		return
	}

	taskID, err = SubmitTask(
		r.Context(),
		api.temporalClient,
		taskID,
		req.Prompt,
		req.RequiresUpload,
		fingerprint,
		ownerID,
		req.Mode,
	)

	if err != nil {
		// check the idempotent error
		if errors.Is(err, ErrIdempotencyConflict) {
			http.Error(
				w,
				"Idempotency key already used with a different request",
				http.StatusConflict,
			)
			return
		}
		WriteAPIError(w, MapTemporalError(err))
		return
	}

	slog.Info("Task submitted successfully",
		"request_id", GetRequestID(r.Context()),
		"task_id", taskID,
	)

	// increament the success task
	//TasksSubmitted.Inc()
	response := SubmitTaskResponse{
		TaskID: taskID,
		Status: "accepted",
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)

	json.NewEncoder(w).Encode(response)
}

// get task

func (api *APIServer) HandleGetTask(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")

	state, err := GetAgentState(
		r.Context(),
		api.temporalClient,
		taskID,
	)

	if err != nil {
		WriteAPIError(w, MapTemporalError(err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(state)
}

func (api *APIServer) HandleCancelTask(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")
	slog.Info("Cancel handler invoked", "task_id", taskID)
	err := CancelTask(
		r.Context(),
		api.temporalClient,
		taskID,
	)
	if err != nil {
		WriteAPIError(w, MapTemporalError(err))
		return
	}

	w.WriteHeader(http.StatusAccepted)
}
func (api *APIServer) HandleListArtifacts(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")

	state, err := GetAgentState(
		r.Context(),
		api.temporalClient,
		taskID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to get artifacts",
			http.StatusInternalServerError,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(state.Artifacts)
}

func (api *APIServer) HandleUpload(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")

	state, err := GetAgentState(
		r.Context(),
		api.temporalClient,
		taskID,
	)

	if err != nil {
		http.Error(w, "Failed to get task status",
			http.StatusInternalServerError)
		return
	}

	if state.Status != StatusWaitingForUpload {
		http.Error(w, "Task is not waiting for upload",
			http.StatusConflict)
		return
	}

	// seting the max reader size to 10 MiB
	const maxUploadSize = 10 * 1024 * 1024

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		maxUploadSize,
	)

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "Invalid file upload",
			http.StatusBadRequest)
		return
	}

	defer file.Close()

	// CHheck for file extension
	filename := header.Filename

	if filename == "" ||
		filename == "." ||
		filename == ".." ||
		strings.ContainsAny(filename, "/\\") {

		http.Error(w, "Invalid filename",
			http.StatusBadRequest)
		return
	}

	// connect to the docker

	dockerClient, err := NewClient()
	if err != nil {
		http.Error(w, "Failed to connect to Docker",
			http.StatusInternalServerError)
		return
	}

	defer dockerClient.Close()

	manager := &SandboxManager{
		docker: dockerClient,
	}

	uploadedPath, err := manager.UploadFromReader(
		r.Context(),
		state.WorkspaceName,
		filename,
		header.Size,
		file,
	)

	if err != nil {
		http.Error(w, "Failed to upload file",
			http.StatusInternalServerError)
		return
	}

	// notify the agent that succesfully uploaded
	err = NotifyUploadComplete(
		r.Context(),
		api.temporalClient,
		taskID,
		uploadedPath,
	)

	if err != nil {
		WriteAPIError(w, MapTemporalError(err))
		return
	}

	w.WriteHeader(http.StatusAccepted)

}

// downalod the file

func (api *APIServer) HandleDownload(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")
	artifactPath := r.URL.Query().Get("path")

	if strings.TrimSpace(artifactPath) == "" {
		http.Error(w, "Artifact path is required",
			http.StatusBadRequest)
		return
	}

	state, err := GetAgentState(
		r.Context(),
		api.temporalClient,
		taskID,
	)

	if err != nil {
		http.Error(w, "Failed to get task status",
			http.StatusInternalServerError)
		return
	}

	artifact, found := state.FindArtifact(artifactPath)

	if !found {
		http.Error(w, "Artifact not found",
			http.StatusNotFound)
		return
	}
	dockerClient, err := NewClient()
	if err != nil {
		http.Error(w, "Failed to connect to Docker",
			http.StatusInternalServerError)
		return
	}

	defer dockerClient.Close()

	manager := &SandboxManager{
		docker: dockerClient,
	}
	w.Header().Set(
		"Content-Type",
		"application/octet-stream",
	)

	w.Header().Set(
		"Content-Disposition",
		mime.FormatMediaType(
			"attachment",
			map[string]string{
				"filename": artifact.Name,
			},
		),
	)
	writer := &TrackingWriter{
		ResponseWriter: w,
	}

	err = manager.DownloadToWriter(
		r.Context(),
		state.WorkspaceName,
		artifact,
		writer,
	)

	if err != nil {
		log.Printf("Download failed: %v", err)

		if !writer.Started {
			w.Header().Del("Content-Disposition")
			w.Header().Del("Content-Type")

			http.Error(w, "Download failed",
				http.StatusInternalServerError)
			return
		}

		panic(http.ErrAbortHandler)
	}
}

// preview handler
func (api *APIServer) HandleStartPreview(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")

	state, err := GetAgentState(
		r.Context(),
		api.temporalClient,
		taskID,
	)
	if err != nil {
		http.Error(w, "Failed to get task status", 500)
		return
	}

	if state.Status != StatusCompleted {
		http.Error(w, "Task is not completed", 409)
		return
	}

	dockerClient, err := NewClient()
	if err != nil {
		http.Error(w, "Failed to connect to Docker", 500)
		return
	}
	defer dockerClient.Close()

	manager := &SandboxManager{
		docker: dockerClient,
	}

	previewURL, err := manager.StartPreview(
		r.Context(),
		state.WorkspaceName,
	)
	if err != nil {
		log.Printf("Failed to start preview: %v", err)
		var contentError *previewContentError
		if errors.As(err, &contentError) {
			http.Error(w, contentError.Error(), http.StatusUnprocessableEntity)
			return
		}
		http.Error(w, "Failed to start preview", 500)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"preview_url": previewURL,
	})
}

// stop the preview

func (api *APIServer) HandleStopPreview(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")

	state, err := GetAgentState(
		r.Context(),
		api.temporalClient,
		taskID,
	)
	if err != nil {
		http.Error(w, "Failed to get task status", 500)
		return
	}

	dockerClient, err := NewClient()
	if err != nil {
		http.Error(w, "Failed to connect to Docker", 500)
		return
	}
	defer dockerClient.Close()

	manager := &SandboxManager{
		docker: dockerClient,
	}

	err = manager.StopPreview(
		r.Context(),
		state.WorkspaceName,
	)
	if err != nil {
		log.Printf("Failed to stop preview: %v", err)
		http.Error(w, "Failed to stop preview", 500)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func RunServer() error {

	// loading the keys

	keys, err := LoadAPIKeys()
	if err != nil {
		return err
	}

	provider, err := InitTracing(
		context.Background(),
		"agentplane-api",
	)

	if err != nil {
		return fmt.Errorf("failed to initialize tracing: %w", err)
	}

	// Shutdown tracing after the server stops.
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := provider.Shutdown(shutdownCtx); err != nil {
			slog.Error("Failed to shut down tracing", "error", err)
		}
	}()

	// add the interceptor

	tracingInterceptor, err := NewTemporalTracingInterceptor()
	if err != nil {
		return fmt.Errorf(
			"failed to create tracing interceptor: %w", err,
		)
	}

	// create the client

	c, err := client.Dial(client.Options{
		HostPort: temporalAddress(),
		Interceptors: []interceptor.ClientInterceptor{
			tracingInterceptor,
		},
	})

	if err != nil {
		return fmt.Errorf("connect to Temporal: %w", err)
	}

	defer c.Close()
	// Initalze the metrics

	InitMetrics()

	// init tracing

	api := &APIServer{
		temporalClient: c,
	}
	limiter := NewUserRateLimiter()
	mux := http.NewServeMux()

	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /healthz", api.HandleHealth)

	mux.HandleFunc("POST /tasks", RateLimitMiddleware(limiter, api.HandleSubmitTask))

	mux.HandleFunc(
		"GET /tasks/{id}",
		RequireTaskOwner(c, api.HandleGetTask),
	)

	mux.HandleFunc(
		"POST /tasks/{id}/cancel",
		RequireTaskOwner(c, api.HandleCancelTask),
	)

	mux.HandleFunc(
		"POST /tasks/{id}/instructions",
		RequireTaskOwner(c, api.HandleInstruction),
	)

	mux.HandleFunc(
		"GET /tasks/{id}/artifacts",
		RequireTaskOwner(c, api.HandleListArtifacts),
	)

	mux.HandleFunc(
		"POST /tasks/{id}/upload",
		RequireTaskOwner(c, api.HandleUpload),
	)

	mux.HandleFunc(
		"GET /tasks/{id}/download",
		RequireTaskOwner(c, api.HandleDownload),
	)

	mux.HandleFunc(
		"POST /tasks/{id}/preview",
		RequireTaskOwner(c, api.HandleStartPreview),
	)

	mux.HandleFunc(
		"DELETE /tasks/{id}/preview",
		RequireTaskOwner(c, api.HandleStopPreview),
	)

	server := &http.Server{
		Addr: envOrDefault("AGENTPLANE_HTTP_ADDR", "127.0.0.1:8080"),
		Handler: otelhttp.NewHandler(
			LoggingMiddleware(
				AuthMiddleware(keys, mux),
			),
			"agentplane-http",
		),

		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()
	go PollActiveAgents(ctx, c)

	serverErr := make(chan error, 1)

	go func() {
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err

	case <-ctx.Done():
		log.Println("Shutdown signal received")
	}

	stop()

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Println("Graceful shutdown failed:", err)
		server.Close()
		return err
	}

	log.Println("Server shut down successfully")

	return nil

}

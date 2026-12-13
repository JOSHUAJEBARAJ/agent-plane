package main

import (
	"encoding/json"
	"fmt"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"go.temporal.io/sdk/client"
)

type APIServer struct {
	temporalClient client.Client
}

// definve the request and response

type SubmitTaskRequest struct {
	Prompt         string `json:"prompt"`
	RequiresUpload bool   `json:"requires_upload"`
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

func (api *APIServer) HandleInstruction(
	w http.ResponseWriter,
	r *http.Request,
) {
	taskID := r.PathValue("id")

	var req InstructionRequest

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Instruction) == "" {
		http.Error(w, "Instruction is required",
			http.StatusBadRequest)
		return
	}

	err = SendInstruction(
		r.Context(),
		api.temporalClient,
		taskID,
		req.Instruction,
	)

	if err != nil {
		http.Error(w, "Failed to send instruction",
			http.StatusInternalServerError)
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
	var req SubmitTaskRequest

	err := json.NewDecoder(r.Body).Decode(&req)

	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	// check fi the prompty is empty
	if strings.TrimSpace(req.Prompt) == "" {
		http.Error(w, "Prompt is required", http.StatusBadRequest)
		return
	}

	// send the request to the pass
	taskID := fmt.Sprintf("agent-%d", time.Now().UnixNano())
	taskID, err = SubmitTask(
		r.Context(),
		api.temporalClient,
		taskID,
		req.Prompt,
		req.RequiresUpload,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to submit task",
			http.StatusInternalServerError,
		)
		return
	}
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
		http.Error(
			w,
			"Failed to get task status",
			http.StatusInternalServerError,
		)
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

	err := CancelTask(
		r.Context(),
		api.temporalClient,
		taskID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to cancel task",
			http.StatusInternalServerError,
		)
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
		http.Error(w, "Failed to notify agent",
			http.StatusInternalServerError)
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

	// create the client

	c, err := client.Dial(client.Options{
		HostPort: "localhost:7233",
	})

	if err != nil {
		return fmt.Errorf("connect to Temporal: %w", err)
	}

	defer c.Close()
	api := &APIServer{
		temporalClient: c,
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", api.HandleHealth)
	mux.HandleFunc("POST /tasks", api.HandleSubmitTask)
	mux.HandleFunc("GET /tasks/{id}", api.HandleGetTask)
	mux.HandleFunc(
		"POST /tasks/{id}/cancel",
		api.HandleCancelTask,
	)
	mux.HandleFunc(
		"POST /tasks/{id}/instructions",
		api.HandleInstruction,
	)
	mux.HandleFunc(
		"GET /tasks/{id}/artifacts",
		api.HandleListArtifacts,
	)
	mux.HandleFunc(
		"POST /tasks/{id}/upload",
		api.HandleUpload,
	)
	mux.HandleFunc(
		"GET /tasks/{id}/download",
		api.HandleDownload,
	)
	mux.HandleFunc(
		"POST /tasks/{id}/preview",
		api.HandleStartPreview,
	)
	mux.HandleFunc(
		"DELETE /tasks/{id}/preview",
		api.HandleStopPreview,
	)

	return http.ListenAndServe("127.0.0.1:8080", mux)
}

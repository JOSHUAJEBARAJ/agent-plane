package agentplane

type AgentStatus string

const (
	StatusPending          AgentStatus = "PENDING"
	StatusProvisioning     AgentStatus = "PROVISIONING"
	StatusWaitingForUpload AgentStatus = "WAITING_FOR_UPLOAD"
	StatusRunning          AgentStatus = "RUNNING"
	StatusCleaningUp       AgentStatus = "CLEANING_UP"
	StatusCompleted        AgentStatus = "COMPLETED"
	StatusFailed           AgentStatus = "FAILED"
	StatusCancelled        AgentStatus = "CANCELLED"
)

type AgentState struct {
	Status        AgentStatus `json:"status"`
	Iteration     int         `json:"iteration"`
	CurrentTool   string      `json:"current_tool"`
	Error         string      `json:"error,omitempty"`
	Result        string      `json:"result,omitempty"`
	TotalTokens   int         `json:"total_tokens"`
	Artifacts     []Artifact  `json:"artifacts"`
	WorkspaceName string      `json:"workspace_name"`
}

// new artifact model

type Artifact struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Description string `json:"description"`
	Size        int64  `json:"size"`
}

func (s *AgentState) UpsertArtifact(artifact Artifact) {
	for i, existing := range s.Artifacts {
		if existing.Path == artifact.Path {
			s.Artifacts[i] = artifact
			return
		}
	}

	s.Artifacts = append(s.Artifacts, artifact)
}

func (s *AgentState) FindArtifact(filePath string) (Artifact, bool) {
	for _, artifact := range s.Artifacts {
		if artifact.Path == filePath {
			return artifact, true
		}
	}

	return Artifact{}, false
}

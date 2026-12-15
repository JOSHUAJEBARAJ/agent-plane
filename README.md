# AgentPlane

**A general-purpose, durable AI agent execution platform built in Go.**

AgentPlane turns natural-language tasks into tool-driven execution inside isolated Docker environments. It combines a custom agent runtime with Temporal workflows, persistent workspaces, resource controls and end-to-end observability.

Instead of building a separate agent for every use case, AgentPlane provides a common execution layer for tasks such as generating websites, analyzing CSV files and running code.

> **Status:** Portfolio-grade MVP. Designed for controlled local development and trusted workloads; not a production security boundary for hostile multi-tenant workloads.

## Features

- **Agent runtime:** OpenAI-compatible LLM integration, structured tool calling, iterative execution, token and iteration budgets.
- **Durable execution:** Temporal workflow history, activity retries, timeouts, heartbeats, cancellation and user instructions via signals.
- **Sandbox lifecycle:** Docker provisioning, command execution, bounded output, resource limits and cleanup.
- **Persistent workspaces:** Docker volumes, file uploads, artifact registration and downloads, and dedicated local website previews.
- **Concurrency control:** Workflow-backed semaphore for limiting concurrent agent sandboxes, with reconciliation of permits held by terminated workflows.
- **API:** Asynchronous task submission, status tracking, cancellation, idempotency keys, bearer authentication, task ownership checks and per-user rate limiting.
- **Security controls:** Non-root execution, dropped Linux capabilities, no-new-privileges, workspace path validation, tool policies and per-sandbox internal networks with proxy-mediated egress.
- **Observability:** Structured logs, Prometheus metrics, Grafana dashboards and distributed tracing with OpenTelemetry and Jaeger.

## Architecture

```mermaid
flowchart TD
    U[User / CLI] --> API[Go REST API]
    API --> T[Temporal Server]
    T --> W[Temporal Worker]
    W --> A[Agent Workflow]
    A --> S[Workflow Semaphore]
    A --> L[LLM Activity]
    L --> M[OpenAI-compatible LLM API]
    A --> R[Tool Execution Activities]
    R --> D[Docker Sandbox Manager]
    D --> C[Agent Sandbox]
    C --> V[(Persistent Workspace)]
    C --> P[Squid Egress Proxy]
    P --> I[External Internet]
    API --> H[Upload / Download / Preview Helpers]
    H --> V
    API -. metrics .-> PR[Prometheus]
    W -. metrics .-> PR
    PR --> G[Grafana]
    API -. traces .-> J[Jaeger]
    W -. traces .-> J
```

### Agent execution lifecycle

1. The API accepts a task and starts a Temporal workflow.
2. The workflow requests a concurrency permit and provisions a sandbox and workspace.
3. If an upload is required, the workflow waits for the upload-complete signal.
4. The runtime sends the conversation and available tool schemas to the LLM.
5. The LLM selects tools; the runtime validates and executes them through activities.
6. Tool results are returned to the model, repeating until completion, cancellation or a configured budget is reached.
7. The runtime cleans up the sandbox and its network, releases the permit after successful cleanup, and retains the workspace for artifact access.

Temporal records workflow progress so a worker restart does not necessarily require restarting the entire task. External activities can be retried; exactly-once execution of external side effects is not guaranteed.

## Technology stack

| Component | Technology |
| --- | --- |
| API and runtime | Go, net/http |
| Workflow orchestration | Temporal, Go SDK |
| Sandboxes | Docker Engine, Moby Go SDK |
| Workspace storage | Docker volumes |
| LLM integration | OpenAI-compatible chat API |
| Network egress | Squid, Docker internal bridge networks |
| Metrics | Prometheus, Tally |
| Dashboards | Grafana |
| Tracing | OpenTelemetry, Jaeger |
| Logging | Go slog |
| Local services | Docker Compose |
| Load testing | k6 |

## Getting started

### Prerequisites

- Go (use the version declared in `go.mod`)
- Docker Engine or Docker Desktop with Docker Compose
- Temporal CLI
- An API key for a compatible LLM provider
- curl; optionally jq and k6

### Start local dependencies

From the repository root:

```bash
docker compose up -d
temporal server start-dev --db-filename temporal.db
```

Run Temporal in a separate terminal. The local database preserves development workflow history across server restarts; it is not a production Temporal deployment.

### Configure and build

```bash
export AGENTPLANE_API_KEYS='alice:alice-secret'
go mod download
go build -o agentplane .
./agentplane --help
```

The API key above is for local examples only. Configure the LLM provider credentials, model and endpoint using the environment variables expected by the current implementation. Start the worker and API server in separate terminals using the executable's worker and API commands. Consult the CLI usage or entry point for the exact command syntax; these launch flags and LLM environment variable names have not been verified against the current repository.

### Local service endpoints

| Service | Address |
| --- | --- |
| AgentPlane API | http://localhost:8080 |
| Temporal gRPC | localhost:7233 |
| Temporal UI | http://localhost:8233 |
| Prometheus | http://localhost:9090 |
| Worker metrics | http://localhost:9091/metrics |
| Grafana | http://localhost:3000 |
| Jaeger UI | http://localhost:16686 |

Check API readiness:

```bash
curl http://localhost:8080/healthz
```

## API examples

All task endpoints require a bearer API key. The examples assume the local key configured above.

### Submit a task

```bash
curl -X POST http://localhost:8080/tasks \
  -H 'Authorization: Bearer alice-secret' \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: website-demo-1' \
  -d '{"prompt":"Create a static portfolio website in /workspace and register index.html as an artifact.","requires_upload":false,"mode":"builder"}'
```

Copy the returned task ID into `TASK_ID` for subsequent requests. Use a new idempotency key for a new logical task.

```bash
export TASK_ID='<returned-task-id>'
curl "http://localhost:8080/tasks/$TASK_ID" \
  -H 'Authorization: Bearer alice-secret'
```

### Upload input data

Submit a task with `requires_upload: true`, then upload a file while the task is waiting for input:

```bash
curl -X POST "http://localhost:8080/tasks/$TASK_ID/upload" \
  -H 'Authorization: Bearer alice-secret' \
  -F 'file=@sample.csv'
```

### Retrieve artifacts

```bash
curl "http://localhost:8080/tasks/$TASK_ID/artifacts" \
  -H 'Authorization: Bearer alice-secret'

curl --fail -o report.txt \
  "http://localhost:8080/tasks/$TASK_ID/download?path=/workspace/report.txt" \
  -H 'Authorization: Bearer alice-secret'
```

Use the actual registered artifact path in the download request.

### Cancel a task

```bash
curl -X POST "http://localhost:8080/tasks/$TASK_ID/cancel" \
  -H 'Authorization: Bearer alice-secret'
```

### API reference

| Method | Endpoint | Purpose |
| --- | --- | --- |
| POST | `/tasks` | Submit a task |
| GET | `/tasks/{id}` | Retrieve task status |
| POST | `/tasks/{id}/cancel` | Request cancellation |
| POST | `/tasks/{id}/instructions` | Send additional instructions |
| POST | `/tasks/{id}/upload` | Upload input file |
| GET | `/tasks/{id}/artifacts` | List registered artifacts |
| GET | `/tasks/{id}/download?path=...` | Download an artifact |
| POST | `/tasks/{id}/preview` | Start local preview |
| DELETE | `/tasks/{id}/preview` | Stop local preview |
| GET | `/healthz` | Health check |
| GET | `/metrics` | API metrics |

## Agent tools

| Tool | Purpose |
| --- | --- |
| `execute_command` | Execute a command in the sandbox |
| `start_background_command` | Start a background process |
| `read_file` | Read workspace files |
| `write_file` | Write workspace files |
| `list_files` | List workspace contents |
| `expose_port` | Discover a published sandbox port |
| `register_artifact` | Register an output file for retrieval |
| `get_current_time` | Retrieve the current time |
| `add` | Basic arithmetic tool |

The `builder` mode allows execution and file-writing tools. The `read-only` policy restricts available tools; verify the exact accepted mode string in the API implementation. Tool policies are not a substitute for filesystem or process isolation.

## Observability

Three Grafana dashboards are available under `grafana/dashboards/` for manual import:

| Dashboard | Panels |
| --- | --- |
| API Overview | Request rate, P95 latency, HTTP 5xx rate, rate-limited requests |
| Agent Execution | Active workflows, submitted tasks, outcomes, P95 execution duration |
| LLM and Tools | Token usage, tool executions, P95 tool latency, tool failure rate |

Configure the Grafana Prometheus data source with `http://prometheus:9090` when both services are running in the same Compose network. Import the exported JSON dashboards and select the data source if prompted.

Jaeger provides distributed traces across the API and worker, including LLM calls and tool execution spans. Structured logs support request correlation and troubleshooting.

Metric caveats: active agents include queued workflows; token counts are not billing records; tool failures may not include every non-zero command exit; histogram quantiles are estimates. API traffic may include monitoring scrapes.

## Reliability and design decisions

| Decision | Rationale and trade-off |
| --- | --- |
| Temporal instead of an in-memory loop | Durable orchestration and recovery, with replay determinism and activity idempotency requirements |
| Docker instead of microVMs | Fast local development and straightforward lifecycle management, but shared-kernel isolation |
| Docker volumes instead of ephemeral container storage | Artifacts survive sandbox removal, but retention and disk consumption require management |
| Custom tool registry instead of an agent framework | Explicit execution control and fewer abstractions, at the cost of maintaining the runtime |
| Workflow semaphore instead of only worker concurrency limits | Bounds admitted agent sandboxes, including workflows waiting between activities; requires reconciliation and careful recovery |
| Per-sandbox networks and shared proxy | Restricts direct egress and cross-sandbox communication, but does not provide a complete network security boundary |
| Single-host Docker deployment | Keeps the MVP reproducible without Kubernetes; distributed scheduling and host failover are deferred |

## Validation and demos

The development implementation has been exercised with workflow execution, worker interruption, cancellation and sandbox cleanup, concurrency limits, file uploads, artifact access, preview lifecycle, network restrictions, load tests and distributed traces. Some negative-path and security tests remain incomplete.

Suggested release demos:

1. **Website generation:** Create a static website, register artifacts, start a preview and open the returned local URL.
2. **CSV analysis:** Submit an upload-required task, upload a CSV and download the generated report.
3. **Durable execution:** Interrupt a worker during a long-running task, restart it against the same Temporal database and inspect workflow history, recovery behavior and cleanup. The exact outcome depends on the interrupted activity and its retry policy.

## Security model and limitations

AgentPlane is intended for controlled local use. Do not expose it directly to untrusted public users.

Implemented controls include resource limits, non-root execution, dropped capabilities, no-new-privileges, bounded command output, execution timeouts, task ownership checks, tool argument validation, path checks and restricted sandbox networking.

Known limitations and deferred work:

- Docker containers share the host kernel; stronger isolation with gVisor or Firecracker is not implemented.
- Filesystem checks are not race-proof. Artifact symlink replacement verification, upload and preview security reviews, and a workspace ownership inconsistency remain unresolved.
- Preview URLs are local but do not implement independent authentication; static file serving needs further hardening.
- Proxy ACLs are not comprehensive protection against SSRF, DNS rebinding or all egress bypasses.
- Automatic reconstruction of lost sandboxes, comprehensive orphan discovery, distributed fencing and safe automatic semaphore recovery are not implemented.
- Semaphore history growth, disk quotas, shared-workspace concurrency and multi-host scheduling require further work.
- API rate limiting is process-local. Development credentials and local Temporal storage are not production configurations.
- Activity retries can repeat external side effects. Command cancellation through sandbox removal has been tested, but standalone exec cancellation is not guaranteed to kill the process.
- Security controls and failure handling have not undergone a comprehensive adversarial audit.

## Roadmap

- Stronger sandbox isolation and filesystem safety.
- Automatic resource reconciliation and recovery.
- Distributed sandbox scheduling and durable artifact storage.
- Production authentication, secret management and network policy.
- Improved metric semantics, dashboard provisioning and automated integration tests.

## Author

Joshua Jebaraj

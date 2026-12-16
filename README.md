# AgentPlane

**A general-purpose, durable AI agent execution platform built in Go.**

AgentPlane turns natural-language tasks into tool-driven execution inside isolated Docker environments. It combines a custom agent runtime with Temporal workflows, persistent workspaces, resource controls and end-to-end observability.

Instead of building a separate agent for every use case, AgentPlane provides a common execution layer for tasks such as generating websites, analyzing CSV files and running code.

> **Status:** Portfolio-grade MVP. Designed for controlled local development and trusted workloads; not a production security boundary for hostile multi-tenant workloads.

## Demo

Portfolio generation, CSV analysis, sandbox controls, concurrent tasks, cancellation and observability.

https://github.com/user-attachments/assets/d33efea2-82b6-4ab5-ad71-1ae6a7970ada

## Features

- **Agent workspace:** Dark React UI for task submission, uploads, concurrent task monitoring, cancellation, instructions, artifacts, previews and infrastructure links, with a server-side authenticated proxy.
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
    UI[React frontend] --> PX[Server-side API proxy]
    PX --> API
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
| Frontend | React, TypeScript, Vite, Tailwind CSS, shadcn/ui and Lucide |
| Frontend serving and API proxy | Node.js |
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

- Docker Engine or Docker Desktop with Docker Compose
- An API key for an OpenAI-compatible LLM provider
- curl; optionally Go (version in `go.mod`), jq and k6 for development

### Run all services in Docker

From the repository root:

```bash
cp .env.example .env
# Edit .env: set AGENTPLANE_API_KEYS and your LLM endpoint, key and model.
docker compose up -d --build --wait
```

Compose runs the React frontend and its server-side API proxy, API, Temporal worker, persistent Temporal development server (including its UI), Squid proxy, Jaeger, Prometheus and Grafana. A one-shot `sandbox-image` service downloads the Python image required by dynamically created sandboxes, workspace helpers and previews; it exits successfully after preparation. Go and the Temporal CLI are not required on the host.

Open **[AgentPlane UI](http://localhost:4173)** after startup. For frontend development at **[http://localhost:5173](http://localhost:5173)**, installation instructions and configuration, see [frontend/README.md](frontend/README.md). The UI stores task references locally and keeps backend credentials in its server-side proxy.

All published ports bind to host loopback. The API and worker use the host Docker socket to manage sibling containers and volumes. They run as root to access the standard socket; this grants host-level Docker privileges and is intended for trusted local development. Set `DOCKER_SOCKET` in `.env` for a nonstandard socket path.

Temporal history, Prometheus data and Grafana data use named volumes. A one-shot `temporal-data-init` service sets the Temporal data directory ownership to UID/GID `1000:1000` before the server starts; it exits successfully after preparation. Existing host `temporal.db` files are left untouched; the container starts with its own database. Temporal uses its [persistent development server](https://docs.temporal.io/cli/command-reference/server), which is intended for local development.

```bash
docker compose ps
docker compose logs -f frontend api worker
docker compose down
```

`down` retains data volumes. Do not add `--volumes` unless you intend to delete the Compose-managed data. Dynamically created workspaces and previews retain their existing lifecycle; stopping Compose does not remove them.

Grafana provisions its Prometheus data source and all three dashboards automatically. Login uses the credentials in `.env` (defaults in the example: `admin` / `admin`). For an existing Grafana volume, its stored login remains in effect.

### Repository layout

```text
cmd/agentplane/                 Executable entry point
internal/agentplane/            API, CLI, workflows, runtime and sandbox management
  cli.go                       Command dispatch
  llm.go                       LLM client and protocol types
  config.go                    Environment configuration
  server.go, auth*.go           HTTP API and authentication
  workflow.go, activities.go    Durable agent execution
  sandbox*.go, workspace.go    Docker isolation and artifacts
deploy/
  docker/Dockerfile            Multi-stage application image
  proxy/squid.conf             Sandbox egress policy
  prometheus/prometheus.yml    Container service scrape targets
  grafana/                     Dashboards and provisioning
frontend/                      React UI, typed client and server-side API proxy
  src/                         Task workspace, local history and observability links
  server/                      Development/production proxy (credentials stay here)
examples/inputs/               Sample upload files
tests/load/                    k6 load tests
docker-compose.yaml            Complete local stack
.env.example                   Configuration template
```

The runtime remains one internal Go package because the API, workflow activities and tool registry share types and lifecycle behavior. API and worker run as separate containers using the same image.

### Configuration

| Variable | Purpose | Host default |
| --- | --- | --- |
| `AGENTPLANE_API_KEYS` | Comma-separated `user:secret` bearer keys | Required by API |
| `LLM_BASE_URL` | Provider API URL, including `/v1` where required | Required for task execution |
| `LLM_API_KEY` | Provider credential | Required for task execution |
| `LLM_MODEL` | Provider model ID | Required for task execution |
| `TEMPORAL_ADDRESS` | Temporal gRPC endpoint | `localhost:7233` |
| `AGENTPLANE_HTTP_ADDR` | API listen address | `127.0.0.1:8080` |
| `AGENTPLANE_WORKER_METRICS_ADDR` | Worker metrics listen address | `127.0.0.1:9091` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | OTLP trace endpoint | `http://localhost:4317` |
| `DOCKER_SOCKET` | Host socket mounted by Compose | `/var/run/docker.sock` |
| `FRONTEND_API_KEY` | Select the frontend account when multiple API users exist | Single configured user |
| `GRAFANA_URL`, `TEMPORAL_UI_URL`, `JAEGER_URL`, `PROMETHEUS_URL` | Browser-facing links on the Infrastructure page | Local service endpoints below |

Compose sets the internal service addresses and listen interfaces automatically. `.env` configures Compose; host Go processes require exported environment variables. API and worker can start without LLM settings, but task execution requires all three LLM variables.

### Build or run the CLI locally

```bash
go build -o bin/agentplane ./cmd/agentplane
export AGENTPLANE_API_KEYS='alice:alice-secret'
# With the Compose stack running, CLI commands connect to localhost:7233.
./bin/agentplane submit "What time is it?"
./bin/agentplane status <workflow-id>
```

To run host processes instead of the API and worker containers, stop those two services and export your LLM variables, then run `./bin/agentplane worker` and `./bin/agentplane server` in separate terminals.

### Local service endpoints

| Service | Address |
| --- | --- |
| AgentPlane UI (Compose / production) | http://localhost:4173 |
| AgentPlane UI (local development) | http://localhost:5173 |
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
  -F 'file=@examples/inputs/sales.csv'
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
| `register_artifact` | Register an output file for retrieval |
| `get_current_time` | Retrieve the current time |
| `add` | Basic arithmetic tool |

The `builder` mode allows execution and file-writing tools. The `read_only` mode restricts tools to reading, listing, time and arithmetic. Tool policies are not a substitute for filesystem or process isolation.

## Observability

Three Grafana dashboards are available under `deploy/grafana/dashboards/` and provisioned automatically:

| Dashboard | Panels |
| --- | --- |
| API Overview | Request rate, P95 latency, HTTP 5xx rate, rate-limited requests |
| Agent Execution | Active workflows, submitted tasks, outcomes, P95 execution duration |
| LLM and Tools | Token usage, tool executions, P95 tool latency, tool failure rate |

The provisioned Prometheus data source uses `http://prometheus:9090`. Prometheus scrapes the API at `api:8080` and the worker at `worker:9091` on the Compose network.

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

Run the Go checks after changes:

```bash
go test ./...
go vet ./...
```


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
- Improved metric semantics and broader automated integration tests.

## Author

Joshua Jebaraj

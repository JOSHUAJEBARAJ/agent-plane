# AgentPlane frontend

A local agent workspace built with React, TypeScript, Vite, Tailwind CSS, source-owned shadcn/ui components (Radix primitives, CVA and `cn`), and Lucide icons. The browser uses a typed API client; a small Node server proxies the existing Go endpoints and keeps the bearer credential out of browser code.

## Run with Docker Compose

From the repository root, configure the existing `.env` with backend API and LLM settings, then:

```bash
docker compose up -d --build --wait
```

Open **[AgentPlane](http://localhost:4173)**. The frontend container proxies to `http://api:8080`; that internal address is never used as a browser link. The production image runs as the unprivileged `node` user and does not mount the Docker socket.

With a single `AGENTPLANE_API_KEYS=user:secret` entry, the proxy selects that user's key server-side. For multiple users, set `FRONTEND_API_KEY` in the root `.env` to the specific user's secret. The frontend is a trusted, single-user local workspace, not a multi-user login service. Backend bearer authentication, ownership checks, rate limiting and tool policy remain enabled.

## Local development

Use Node **24 LTS** (minimum 22.12) and npm. Start the Go API and worker through Compose, then:

```bash
cd frontend
npm ci
# Optional: create .env from .env.example to override the defaults.
npm run dev
```

Open **[http://localhost:5173](http://localhost:5173)**. Both the React app and the proxy share this origin. The server automatically reads the single backend user from the repository root `.env`; there is no need to paste a key into the UI. Vite hot-reloads React/CSS changes. Restart the command after editing server files or environment configuration.

You can start only the backend stack during UI development:

```bash
docker compose up -d api worker squid jaeger prometheus grafana
```

If your system has a low filesystem watcher limit, Vite can use polling with `FRONTEND_POLLING=1 npm run dev`.

## Production build and local serving

```bash
npm run build
npm start
```

Open **[http://localhost:4173](http://localhost:4173)**. `npm run preview` also uses this secure production server. Do not serve `dist/` alone with a generic static server: `/api` needs the Node proxy and `/app-config.json` supplies the runtime infrastructure links.

## Server configuration

For host development, configuration precedence is process environment, `frontend/.env`, then root `.env`. Empty `AGENTPLANE_API_KEY` falls back to the single configured backend user. Configuration is read at server startup.

| Variable | Purpose | Default |
| --- | --- | --- |
| `AGENTPLANE_API_KEY` | Explicit proxy bearer secret; server-side only | Single root backend user |
| `AGENTPLANE_API_URL` | Backend origin for host development | `http://127.0.0.1:8080` |
| `FRONTEND_HOST` | Listen interface | `127.0.0.1` (Docker: `0.0.0.0`) |
| `FRONTEND_PORT` | Listen port | Dev `5173`; production `4173` |
| `FRONTEND_ALLOWED_HOSTS` | Additional trusted hostnames, comma-separated | Loopback hosts only |
| `FRONTEND_POLLING` | Set to `1` for Vite filesystem polling | Disabled |
| `GRAFANA_URL` | Browser-facing dashboard link | `http://localhost:3000` |
| `TEMPORAL_UI_URL` | Browser-facing workflow UI link | `http://localhost:8233` |
| `JAEGER_URL` | Browser-facing trace UI link | `http://localhost:16686` |
| `PROMETHEUS_URL` | Browser-facing metrics link | `http://localhost:9090` |

In Compose, set `FRONTEND_API_KEY` in the root `.env` to provide `AGENTPLANE_API_KEY` to the frontend service. The other link variables work from the root `.env` too. Never prefix credentials with `VITE_`: Vite makes those values available to browser bundles. Example files contain no real credentials and real `.env` files are ignored by Git.

The proxy injects its own `Authorization` header, allows only the implemented backend routes/methods, streams file uploads/downloads, rejects cross-origin requests and untrusted hosts, and requires the `X-AgentPlane-Client: web` header for API calls. The runtime config response exposes only service links and an opaque account scope used to partition local history. Production serves files from `dist/` only. The frontend is bound to loopback for trusted local use; it does not implement internet-facing user authentication.

## Task flows

- **Submission:** choose Builder (`builder`) or Read-only (`read_only`), enter a prompt, optionally attach one file, then run. Prompt/instruction limits follow the backend's 16,000 UTF-8 byte limit. Each logical submission has an idempotency key reused for retries after an uncertain network response.
- **Upload:** submit with `requires_upload: true`, poll until `WAITING_FOR_UPLOAD`, then upload multipart field `file`. The backend limits the complete multipart body to 10 MiB; the UI leaves header overhead and limits the file to just under 9.9 MiB. If an upload fails or you reload before uploading, choose the file again in Execution. The task stays visible and cancellable while waiting.
- **Monitoring:** all locally known active tasks are polled independently every 1.5 seconds, even when another task or Infrastructure is selected. Calls for the same task never overlap. Polling stops at `COMPLETED`, `FAILED`, or `CANCELLED`. Network errors do not discard the last real state or resubmit tasks; monitoring retries automatically.
- **Instructions:** available in `RUNNING`; the backend reads them before the next LLM iteration. A success message means the signal was accepted, not that the agent has acted on it.
- **Cancellation:** the UI shows that cancellation was requested and continues polling for the backend's terminal state and cleanup.
- **Artifacts:** list registered outputs, infer a file-type label from the extension, and download the registered path through the authenticated proxy. An empty result means no files have been registered, not necessarily that the workspace is empty.
- **Preview:** enabled only after `COMPLETED`. The backend serves static files with Python. It uses the workspace root when it contains `index.html`; otherwise it selects the only nested `index.html`, or falls back to a single `.html`/`.htm` file such as `portfolio.html`. It serves the containing folder and opens the selected file directly, including files in nested project folders. Dependency folders and symlinks are excluded from discovery. If no HTML files or multiple possible homepages are found, Preview displays an explanation; for multiple websites, place the intended homepage at the workspace root or keep a single website. Start, refresh, open in a new tab, or stop the preview. The iframe is sandboxed; an open-tab link remains available for browser restrictions. Preview URLs point to the Docker host's localhost; use the same machine. Web servers with an application backend are not supported by this static preview API. Leaving a task or refreshing the app does not stop its preview; select the task and start/reconnect the preview to stop it.
- **History:** the backend has no listing endpoint. Task IDs, prompts, mode, submission time, last state and up to 80 browser observations are saved to account-scoped `localStorage`. This is browser-local data, not a server audit log. Use a trusted browser; prompts and filenames may be sensitive. Files themselves are not persisted. Clearing browser storage, changing accounts, or switching browser profiles loses those local references. Up to the latest 100 saved references are restored.

## Actual backend limits

The backend has no task listing, execution event/log stream, reasoning trace, numeric percentage progress, or provider/model configuration endpoint. Its status response also omits original prompt, execution mode and submission timestamp; the UI remembers those from submission. The UI only displays current state and browser-observed changes, which may miss fast transitions between polls. It never invents model thoughts, tool output, logs, metrics or final responses. Completed task status includes `result`, the final assistant answer saved in Temporal. Execution displays that response; registered artifacts provide generated files, and infrastructure tools provide deeper inspection. Previously completed tasks are supported too.

A worker restart may leave status unchanged while Temporal waits for the worker or an activity timeout. The frontend keeps polling and shows the last actual backend state. Recovery behavior follows the existing workflow retry policies; it does not promise exactly-once tool execution or successful recovery of every interrupted activity.

## Checks

```bash
npm run build
npm test
```

Proxy tests check route restrictions, same-origin protection, server-side credential injection and download headers. They do not replace live-backend verification.

Live HTTP verification covered concurrent website and CSV tasks, waiting-for-upload sequencing, artifact downloads with content checks (CSV revenue total `100000`), preview start/content/stop, cancellation, and an instruction confirmed in a generated artifact. A separate upload-waiting workflow retained its state across a worker stop/start. Production HTTP checks also confirmed asset serving, backend connectivity, origin restrictions, hidden/server-file protection, and credential exclusion from the bundle and runtime config. Visual layout and browser interactions still require manual verification.

## Source layout

```text
src/components/       Composer, task workspace, sidebar, infrastructure, status/notice
src/components/ui/    Local shadcn/ui Button and accessible Radix Tabs
src/hooks/use-tasks.ts Concurrent polling, local history and upload coordination
src/lib/api.ts        Typed backend client and error handling
src/lib/types.ts      Verified Go request/response and lifecycle types
server/               Local/production Node server, configuration and secure proxy
```

UI components follow the source-owned shadcn pattern with Radix accessibility primitives. Extend them with the [shadcn Vite workflow](https://ui.shadcn.com/docs/installation/vite). Styling uses the [Tailwind Vite plugin](https://tailwindcss.com/docs/installation/using-vite); secrets remain outside [Vite's browser environment](https://vite.dev/guide/env-and-mode).

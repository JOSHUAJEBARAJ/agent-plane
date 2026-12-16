import { useEffect, useRef, useState } from "react";
import {
  ArrowDownToLine,
  ArrowUpRight,
  Box,
  Check,
  ChevronRight,
  CircleCheck,
  Clock3,
  Copy,
  File,
  FileCode2,
  Globe2,
  Hash,
  Info,
  Loader2,
  MessageSquarePlus,
  Paperclip,
  Play,
  Radio,
  RefreshCw,
  Send,
  Square,
  Terminal,
  Workflow,
  X,
} from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { cn, formatBytes, timeLabel } from "@/lib/utils";
import {
  statusLabels,
  terminal,
  type Artifact,
  type TaskRecord,
} from "@/lib/types";
import { Button } from "./ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "./ui/tabs";
import { StatusBadge } from "./status-badge";
import { Notice } from "./notice";

const statusDescriptions: Record<string, string> = {
  PENDING: "Waiting for a worker and an available sandbox permit.",
  PROVISIONING:
    "Preparing an isolated Docker sandbox and persistent workspace.",
  WAITING_FOR_UPLOAD:
    "The workspace is ready. Upload the attached file to continue.",
  RUNNING:
    "Your agent is executing. You can leave this page; the workflow continues.",
  CLEANING_UP:
    "Releasing sandbox resources and preserving generated artifacts.",
  COMPLETED:
    "Execution finished. Read the agent response below, explore artifacts, or start a website preview.",
  FAILED: "Execution ended with an error. The backend details are shown below.",
  CANCELLED:
    "The task was cancelled. Any registered artifacts remain available.",
};
export function Workspace({
  task,
  refresh,
  upload,
  pollError,
  uploadError,
  uploading,
  lastChecked,
}: {
  task: TaskRecord;
  refresh: (id: string) => Promise<void>;
  upload: (id: string, file: File) => Promise<void>;
  pollError?: string;
  uploadError?: string;
  uploading?: boolean;
  lastChecked?: string;
}) {
  const state = task.state;
  const status = state?.status;
  const active = !terminal(status);
  const [tab, setTab] = useState("execution");
  const [instruction, setInstruction] = useState("");
  const [action, setAction] = useState("");
  const [actionError, setActionError] = useState("");
  const [feedback, setFeedback] = useState("");
  const [cancelRequested, setCancelRequested] = useState(false);
  const [copied, setCopied] = useState(false);
  const uploadInput = useRef<HTMLInputElement>(null);
  // Refresh cached terminal tasks too: their saved workflow result may have
  // become available since this browser last fetched the status response.
  useEffect(() => {
    void refresh(task.id);
  }, [task.id, refresh]);
  const perform = async (name: string, operation: () => Promise<void>) => {
    setAction(name);
    setActionError("");
    setFeedback("");
    try {
      await operation();
      await refresh(task.id);
    } catch (error) {
      setActionError(errorMessage(error));
    } finally {
      setAction("");
    }
  };
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(task.id);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setActionError(
        "Clipboard unavailable. Select and copy the task ID manually.",
      );
    }
  };
  return (
    <div className="workspace page-enter">
      <div className="workspace-breadcrumb">
        <span>Workspace</span>
        <ChevronRight size={13} />
        <span>Task execution</span>
        <span className="ml-auto workspace-time">
          {new Date(task.submittedAt).toLocaleString([], {
            dateStyle: "medium",
            timeStyle: "short",
          })}
        </span>
      </div>
      <div className="workspace-heading">
        <div>
          <div className="task-identifier">
            <Hash size={12} />
            <span>{task.id}</span>
            <button
              className="icon-button"
              aria-label="Copy task ID"
              onClick={() => void copy()}
            >
              {copied ? <Check size={13} /> : <Copy size={13} />}
            </button>
          </div>
          <h1>{task.prompt}</h1>
        </div>
        <StatusBadge status={status} />
      </div>
      <div className="task-context">
        <span>
          <Terminal size={13} />
          {task.mode === "read_only" ? "Read-only" : "Builder"}
        </span>
        <span>
          <Box size={13} />
          Isolated sandbox
        </span>
        {task.fileName && (
          <span>
            <Paperclip size={13} />
            {task.fileName}
          </span>
        )}
      </div>
      {pollError && (
        <Notice>
          {pollError}{" "}
          <button className="text-link" onClick={() => void refresh(task.id)}>
            Retry now
          </button>
        </Notice>
      )}
      <div className="metrics-grid">
        <Metric
          label="Agent status"
          icon={Radio}
          value={status ? statusLabels[status] || status : "Connecting…"}
        />
        <Metric
          label="Iteration"
          icon={Workflow}
          value={state ? String(state.iteration) : "—"}
        />
        <Metric
          label="Current tool"
          icon={Terminal}
          value={state?.current_tool || "—"}
          mono
        />
        <Metric
          label="Tokens used"
          icon={Hash}
          value={state ? state.total_tokens.toLocaleString() : "—"}
        />
      </div>
      <Tabs value={tab} onValueChange={setTab}>
        <div className="workspace-tabbar">
          <TabsList aria-label="Task workspace">
            <TabsTrigger value="execution">
              <Terminal />
              Execution
            </TabsTrigger>
            <TabsTrigger value="preview">
              <Globe2 />
              Preview
            </TabsTrigger>
            <TabsTrigger value="artifacts">
              <File />
              Artifacts
              {(state?.artifacts?.length ?? 0) > 0 && (
                <span className="tab-count">{state?.artifacts?.length}</span>
              )}
            </TabsTrigger>
          </TabsList>
          <div className="poll-indicator">
            <span
              className={cn(
                "connection-dot",
                !pollError && "connection-online",
              )}
            />
            {pollError ? "Reconnecting" : active ? "Live · 1.5s" : "Up to date"}
          </div>
        </div>
        <TabsContent value="execution">
          <section className="execution-panel">
            <div className="panel-heading">
              <h2>Execution overview</h2>
              {active && (
                <Button
                  variant="destructive"
                  size="sm"
                  disabled={Boolean(action) || cancelRequested}
                  onClick={() =>
                    void perform("cancel", async () => {
                      await api.cancel(task.id);
                      setCancelRequested(true);
                      setFeedback(
                        "Cancellation requested. Waiting for the backend to confirm and clean up.",
                      );
                    })
                  }
                >
                  {action === "cancel" ? (
                    <Loader2 className="animate-spin" />
                  ) : (
                    <Square size={12} />
                  )}
                  {cancelRequested ? "Cancellation requested" : "Cancel task"}
                </Button>
              )}
            </div>
            <div className="execution-current">
              <div
                className={cn(
                  "execution-state-icon",
                  terminal(status) && "execution-state-terminal",
                )}
              >
                {active ? (
                  <Workflow size={24} />
                ) : status === "COMPLETED" ? (
                  <CircleCheck size={24} />
                ) : (
                  <Square size={22} />
                )}
              </div>
              <div>
                <h3>
                  {status
                    ? statusLabels[status] || status
                    : "Connecting to workflow"}
                </h3>
                <p>
                  {status
                    ? statusDescriptions[status] ||
                      "Displaying the state returned by the backend."
                    : "Waiting for the first status response from the backend."}
                </p>
              </div>
              {active && (
                <span className="live-bars" aria-hidden="true">
                  <i />
                  <i />
                  <i />
                </span>
              )}
            </div>
            {state?.error && (
              <div className="backend-error">
                <span>BACKEND ERROR</span>
                <pre>{state.error}</pre>
              </div>
            )}
            {status === "WAITING_FOR_UPLOAD" && (
              <div className="upload-waiting">
                <Paperclip size={18} />
                <div>
                  <strong>
                    {uploading
                      ? "Uploading your file…"
                      : task.uploadComplete
                        ? "Upload accepted. Waiting for agent…"
                        : "Ready for your attachment"}
                  </strong>
                  <p>
                    {uploadError ||
                      (task.uploadComplete
                        ? "The upload signal has been sent to the workflow."
                        : "Uploads start only after the workspace is ready. If you refreshed the page, select the file again.")}
                  </p>
                </div>
                <input
                  ref={uploadInput}
                  className="sr-only"
                  type="file"
                  aria-label="Choose upload file"
                  onChange={(e) => {
                    const file = e.target.files?.[0];
                    if (file)
                      void upload(task.id, file).catch((error) =>
                        setActionError(errorMessage(error)),
                      );
                    e.target.value = "";
                  }}
                />
                <Button
                  variant="outline"
                  size="sm"
                  disabled={uploading || task.uploadComplete}
                  onClick={() => uploadInput.current?.click()}
                >
                  {uploading ? (
                    <Loader2 className="animate-spin" />
                  ) : (
                    <Paperclip />
                  )}
                  {uploadError ? "Retry upload" : "Choose file"}
                </Button>
              </div>
            )}
          </section>
          {actionError && <Notice>{actionError}</Notice>}
          {feedback && <Notice success>{feedback}</Notice>}
          {status === "COMPLETED" && (
            <section
              className="agent-response-panel"
              aria-label="Agent response"
            >
              <div className="panel-heading">
                <h2>
                  <MessageSquarePlus size={16} />
                  Agent response
                </h2>
                <span>Final answer</span>
              </div>
              {state?.result ? (
                <div className="agent-response-content">{state.result}</div>
              ) : (
                <p className="panel-description">
                  No text response is available. Check Artifacts for any files
                  generated by this task.
                </p>
              )}
            </section>
          )}
          <section className="observations-panel">
            <div className="panel-heading">
              <h2>Observed activity</h2>
              <span>Browser observations</span>
            </div>
            <p className="panel-description">
              State changes seen while this workspace was open. Intermediate
              tool calls may occur between polls.
            </p>
            <div className="observation-list" aria-live="polite">
              {task.observations.length === 0 ? (
                <p className="muted-empty">
                  Waiting for the first backend observation…
                </p>
              ) : (
                [...task.observations].reverse().map((item, index) => (
                  <div className="observation" key={`${item.at}-${index}`}>
                    <span
                      className={cn(
                        "observation-marker",
                        index === 0 && "observation-latest",
                      )}
                    />
                    <div>
                      <strong>
                        {statusLabels[item.status] || item.status}
                      </strong>
                      <span>
                        {item.tool
                          ? `Tool: ${item.tool}`
                          : `Iteration ${item.iteration}`}
                      </span>
                    </div>
                    <time dateTime={item.at}>{timeLabel(item.at)}</time>
                  </div>
                ))
              )}
            </div>
          </section>
          <section className="instruction-panel">
            <div className="panel-heading">
              <h2>
                <MessageSquarePlus size={16} /> Guide your agent
              </h2>
              <span>Additional instructions</span>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!instruction.trim()) return;
                void perform("instruction", async () => {
                  await api.instruct(task.id, instruction.trim());
                  setInstruction("");
                  setFeedback(
                    "Instruction accepted by Temporal. The agent reads it before its next LLM iteration.",
                  );
                });
              }}
            >
              <label className="sr-only" htmlFor="instruction">
                Additional instructions
              </label>
              <textarea
                id="instruction"
                value={instruction}
                disabled={status !== "RUNNING" || Boolean(action)}
                onChange={(e) => setInstruction(e.target.value)}
                placeholder={
                  status === "RUNNING"
                    ? "Add context or adjust the direction…"
                    : "Instructions are available while the agent is running."
                }
              />
              <Button
                type="submit"
                size="icon"
                aria-label="Send instructions"
                disabled={
                  status !== "RUNNING" ||
                  Boolean(action) ||
                  !instruction.trim() ||
                  new TextEncoder().encode(instruction).length > 16000
                }
              >
                {action === "instruction" ? (
                  <Loader2 className="animate-spin" />
                ) : (
                  <Send />
                )}
              </Button>
            </form>
            <p>
              <Info size={12} />
              Instructions are read at iteration boundaries; they do not
              interrupt a tool already running.
            </p>
          </section>
          <div className="workspace-footer">
            <Clock3 size={12} />
            {lastChecked
              ? `Last checked at ${timeLabel(lastChecked)}`
              : "Connecting to the backend"}
            <span>
              {active
                ? "You can safely switch tasks."
                : "Polling stopped for this finished task."}
            </span>
          </div>
        </TabsContent>
        <TabsContent value="preview" forceMount hidden={tab !== "preview"}>
          <Preview task={task} />
        </TabsContent>
        <TabsContent value="artifacts">
          <Artifacts task={task} />
        </TabsContent>
      </Tabs>
    </div>
  );
}
function Metric({
  label,
  icon: Icon,
  value,
  mono,
}: {
  label: string;
  icon: typeof Hash;
  value: string;
  mono?: boolean;
}) {
  return (
    <div className="metric">
      <span>
        <Icon size={13} />
        {label}
      </span>
      <strong className={cn(mono && "font-mono metric-tool")} title={value}>
        {value}
      </strong>
    </div>
  );
}
function Preview({ task }: { task: TaskRecord }) {
  const [url, setURL] = useState("");
  const [version, setVersion] = useState(0);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    if (!url || loaded) return;
    const timer = setTimeout(() => setSlow(true), 10_000);
    return () => clearTimeout(timer);
  }, [url, loaded, version]);
  const start = async () => {
    setBusy("start");
    setError("");
    try {
      const { preview_url } = await api.preview(task.id);
      const parsed = new URL(preview_url);
      if (!["http:", "https:"].includes(parsed.protocol))
        throw new Error("The backend returned an unsupported preview URL.");
      setURL(parsed.href);
      setLoaded(false);
      setSlow(false);
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy("");
    }
  };
  const stop = async () => {
    setBusy("stop");
    setError("");
    try {
      await api.stopPreview(task.id);
      setURL("");
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy("");
    }
  };
  return (
    <div className="preview-panel">
      {error && <Notice>{error}</Notice>}
      {!url ? (
        <div className="empty-state">
          <span className="empty-icon">
            <Globe2 size={30} strokeWidth={1.4} />
          </span>
          <h2>
            {task.state?.status === "COMPLETED"
              ? "Your next idea, live."
              : "A preview, when you’re ready."}
          </h2>
          <p>
            {task.state?.status === "COMPLETED"
              ? "Start a static website preview. AgentPlane finds index.html or a single HTML file such as portfolio.html, including inside project folders."
              : "Website previews become available after the task completes successfully."}
          </p>
          <Button
            onClick={() => void start()}
            disabled={task.state?.status !== "COMPLETED" || Boolean(busy)}
          >
            {busy ? <Loader2 className="animate-spin" /> : <Play />}Start
            preview
          </Button>
          <small>Python static hosting · HTML, CSS, and JavaScript</small>
        </div>
      ) : (
        <>
          <div className="preview-toolbar">
            <div className="preview-address">
              <span className="connection-dot connection-online" />
              <span>{url}</span>
            </div>
            <Button
              variant="ghost"
              size="icon"
              aria-label="Refresh preview"
              onClick={() => {
                setVersion((v) => v + 1);
                setLoaded(false);
                setSlow(false);
              }}
            >
              <RefreshCw />
            </Button>
            <Button variant="outline" size="sm" asChild>
              <a href={url} target="_blank" rel="noopener noreferrer">
                Open tab
                <ArrowUpRight />
              </a>
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label="Stop preview"
              disabled={Boolean(busy)}
              onClick={() => void stop()}
            >
              {busy === "stop" ? <Loader2 className="animate-spin" /> : <X />}
            </Button>
          </div>
          {slow && (
            <Notice>
              The frame has not finished loading. Open the preview in a new tab
              to check browser restrictions or service availability.
            </Notice>
          )}
          <iframe
            key={version}
            src={url}
            title={`Website preview: ${task.prompt}`}
            sandbox="allow-scripts allow-forms allow-same-origin allow-downloads"
            referrerPolicy="no-referrer"
            onLoad={() => setLoaded(true)}
            onError={() =>
              setError(
                "Unable to load the preview frame. Try opening it in a new tab.",
              )
            }
          />
          <p className="preview-caption">
            <Info size={12} />
            Preview runs on the Docker host’s localhost. Open this UI on that
            same machine. Refreshing this page does not stop the preview
            container.
          </p>
        </>
      )}
    </div>
  );
}
function Artifacts({ task }: { task: TaskRecord }) {
  const [items, setItems] = useState<Artifact[]>(task.state?.artifacts ?? []);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [downloading, setDownloading] = useState("");
  const load = async () => {
    setLoading(true);
    setError("");
    try {
      setItems(await api.artifacts(task.id));
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    let alive = true;
    setLoading(true);
    api
      .artifacts(task.id)
      .then((items) => {
        if (alive) setItems(items);
      })
      .catch((error) => {
        if (alive) setError(errorMessage(error));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [task.id, task.state?.artifacts?.length, task.state?.status]);
  return (
    <section className="artifacts-panel">
      <div className="panel-heading">
        <div>
          <h2>
            Generated artifacts{" "}
            <span className="tab-count">{items.length}</span>
          </h2>
          <p className="panel-description">
            Files explicitly registered by your agent.
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => void load()}
          disabled={loading}
        >
          <RefreshCw className={cn(loading && "animate-spin")} />
          Refresh
        </Button>
      </div>
      {error && <Notice>{error}</Notice>}
      {loading && items.length === 0 ? (
        <div className="empty-state">
          <Loader2 className="animate-spin" />
          <p>Loading artifacts…</p>
        </div>
      ) : items.length === 0 ? (
        <div className="empty-state">
          <span className="empty-icon">
            <FileCode2 size={30} strokeWidth={1.4} />
          </span>
          <h2>Good things take shape here.</h2>
          <p>
            No artifacts have been registered yet. Ask the agent to save its
            output and register each file as an artifact.
          </p>
        </div>
      ) : (
        <div className="artifact-list">
          {items.map((artifact) => {
            const extension = artifact.name.includes(".")
              ? artifact.name.split(".").at(-1)?.toUpperCase()
              : "FILE";
            return (
              <div className="artifact" key={artifact.path}>
                <div className="artifact-icon">
                  <FileCode2 size={22} />
                </div>
                <div className="artifact-details">
                  <strong>{artifact.name}</strong>
                  <p>{artifact.description || "No description provided."}</p>
                  <span>
                    {extension} <i>·</i> {formatBytes(artifact.size)} <i>·</i>{" "}
                    <code>{artifact.path}</code>
                  </span>
                </div>
                <Button
                  variant="outline"
                  size="sm"
                  aria-label={`Download ${artifact.name}`}
                  disabled={Boolean(downloading)}
                  onClick={async () => {
                    setDownloading(artifact.path);
                    setError("");
                    try {
                      await api.download(task.id, artifact);
                    } catch (error) {
                      setError(errorMessage(error));
                    } finally {
                      setDownloading("");
                    }
                  }}
                >
                  {downloading === artifact.path ? (
                    <Loader2 className="animate-spin" />
                  ) : (
                    <ArrowDownToLine />
                  )}
                  <span className="download-label">Download</span>
                </Button>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}

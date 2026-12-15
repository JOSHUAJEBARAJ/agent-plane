import { useRef, useState } from "react";
import {
  ArrowRight,
  ArrowUp,
  Braces,
  ChartNoAxesCombined,
  Check,
  Code2,
  Eye,
  Globe2,
  Loader2,
  Paperclip,
  ShieldCheck,
  Terminal,
  Workflow,
  X,
} from "lucide-react";
import { Button } from "./ui/button";
import { Notice } from "./notice";
import { formatBytes } from "@/lib/utils";
import { validateFile } from "@/hooks/use-tasks";
import type { ExecutionMode } from "@/lib/types";
import { errorMessage } from "@/lib/api";

const examples = [
  {
    icon: Globe2,
    title: "Build a portfolio",
    detail: "A personal website, made yours",
    prompt:
      "Build a polished personal portfolio website in /workspace/index.html using self-contained HTML and CSS. Register index.html as an artifact.",
  },
  {
    icon: ChartNoAxesCombined,
    title: "Make sense of your data",
    detail: "Turn a CSV into a useful report",
    prompt:
      "Analyze the attached CSV file using Python. Generate a clear report in /workspace/report.md with totals and useful observations. Register report.md as an artifact.",
  },
  {
    icon: Braces,
    title: "Build an expense tracker",
    detail: "From an idea to a working app",
    prompt:
      "Build a simple expense tracker in /workspace/index.html with self-contained HTML, CSS and JavaScript and browser-local storage. Register index.html as an artifact.",
  },
  {
    icon: Code2,
    title: "Create a Python app",
    detail: "Write code and put it to work",
    prompt:
      "Generate a small Python application that summarizes a list of expenses. Save it in /workspace/app.py, run it with sample inputs, and register app.py as an artifact.",
  },
];
export function Composer({
  submit,
  activeCount,
}: {
  submit: (
    prompt: string,
    mode: ExecutionMode,
    file: File | undefined,
    key: string,
  ) => Promise<string>;
  activeCount: number;
}) {
  const [prompt, setPrompt] = useState("");
  const [mode, setMode] = useState<ExecutionMode>("builder");
  const [file, setFile] = useState<File>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const textarea = useRef<HTMLTextAreaElement>(null);
  const submission = useRef<{ signature: string; key: string } | null>(null);
  const byteLength = new TextEncoder().encode(prompt).length;
  const attach = (picked?: File) => {
    if (!picked) return;
    try {
      validateFile(picked);
      setFile(picked);
      setError("");
    } catch (error) {
      setError(errorMessage(error));
    }
  };
  const onSubmit = async () => {
    if (!prompt.trim() || busy || byteLength > 16000) return;
    setBusy(true);
    setError("");
    const signature = JSON.stringify([
      prompt.trim(),
      mode,
      file?.name,
      file?.size,
      file?.lastModified,
    ]);
    if (submission.current?.signature !== signature)
      submission.current = { signature, key: crypto.randomUUID() };
    try {
      await submit(prompt.trim(), mode, file, submission.current.key);
    } catch (error) {
      setError(errorMessage(error));
      setBusy(false);
    }
  };
  return (
    <div className="landing page-enter">
      <div className="landing-intro">
        <div className="eyebrow">
          <span className="tiny-plane">
            <Workflow size={14} />
          </span>{" "}
          IDEAS IN. POSSIBILITIES OUT.
        </div>
        <h1>
          What should we <span>build?</span>
        </h1>
        <p>Give your agent a task. Let it take care of the execution.</p>
      </div>
      <form
        className="composer"
        onSubmit={(e) => {
          e.preventDefault();
          void onSubmit();
        }}
        onDragOver={(e) => e.preventDefault()}
        onDrop={(e) => {
          e.preventDefault();
          attach(e.dataTransfer.files[0]);
        }}
      >
        <label className="sr-only" htmlFor="prompt">
          Describe your task
        </label>
        <textarea
          ref={textarea}
          id="prompt"
          placeholder="Describe what you want to create, analyze, or automate…"
          value={prompt}
          disabled={busy}
          onChange={(e) => setPrompt(e.target.value)}
          onKeyDown={(e) => {
            if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
              e.preventDefault();
              void onSubmit();
            }
          }}
        />
        {file && (
          <div className="attachment">
            <Paperclip size={14} />
            <span>{file.name}</span>
            <small>{formatBytes(file.size)}</small>
            <button
              type="button"
              aria-label="Remove attachment"
              disabled={busy}
              onClick={() => setFile(undefined)}
            >
              <X size={14} />
            </button>
          </div>
        )}
        <div className="composer-toolbar">
          <div className="composer-tools">
            <input
              ref={input}
              type="file"
              className="sr-only"
              id="attachment"
              aria-label="Attach a file"
              disabled={busy}
              onChange={(e) => {
                attach(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
            <Button
              type="button"
              variant="ghost"
              size="icon"
              title="Attach file (under 9.9 MiB)"
              aria-label="Attach file"
              disabled={busy}
              onClick={() => input.current?.click()}
            >
              <Paperclip />
            </Button>
            <div className="toolbar-divider" />
            <div className="mode-control">
              <Terminal size={14} />
              <select
                aria-label="Execution mode"
                value={mode}
                disabled={busy}
                onChange={(e) => setMode(e.target.value as ExecutionMode)}
              >
                <option value="builder">Builder</option>
                <option value="read_only">Read-only</option>
              </select>
            </div>
          </div>
          <div className="submit-area">
            <span className="keyboard-hint">⌘ / Ctrl ↵</span>
            <Button
              type="submit"
              className="submit-button"
              disabled={busy || !prompt.trim() || byteLength > 16000}
              aria-label="Run task"
            >
              {busy ? (
                <Loader2 className="animate-spin" />
              ) : (
                <ArrowUp size={19} />
              )}
              <span>Run task</span>
            </Button>
          </div>
        </div>
      </form>
      {byteLength > 16000 && (
        <Notice>
          Prompts must be at most 16,000 UTF-8 bytes. Current:{" "}
          {byteLength.toLocaleString()}.
        </Notice>
      )}
      {error && <Notice>{error}</Notice>}
      <div className="composer-note">
        <ShieldCheck size={13} />
        <span>Isolated execution. Durable by design.</span>
        {activeCount > 0 && (
          <span className="active-note">
            {activeCount} {activeCount === 1 ? "task is" : "tasks are"} running
            in the background
          </span>
        )}
      </div>
      <div className="examples-heading">
        <span>A place to start</span>
        <span>
          Or bring your own idea <ArrowRight size={13} />
        </span>
      </div>
      <div className="example-grid">
        {examples.map(
          ({ icon: Icon, title, detail, prompt: example }, index) => (
            <button
              key={title}
              className="example-card"
              disabled={busy}
              onClick={() => {
                setPrompt(example);
                if (index === 1) input.current?.click();
                textarea.current?.focus();
              }}
            >
              <span className={`example-icon example-icon-${index}`}>
                <Icon size={19} strokeWidth={1.6} />
              </span>
              <span>
                <strong>{title}</strong>
                <span>{detail}</span>
              </span>
              <ArrowUp size={14} className="example-arrow" />
            </button>
          ),
        )}
      </div>
      <div className="landing-capabilities">
        <span>
          <Check size={13} /> Real tools, real execution
        </span>
        <span>
          <Workflow size={13} /> Resumable workflows
        </span>
        <span>
          <Eye size={13} /> End-to-end visibility
        </span>
      </div>
    </div>
  );
}

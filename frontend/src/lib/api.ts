import type { AgentState, AppConfig, Artifact, ExecutionMode } from "./types";

export class APIError extends Error {
  constructor(
    public status: number,
    message: string,
    public retryAfter?: string | null,
  ) {
    super(message);
    this.name = "APIError";
  }
}
async function request(
  path: string,
  options: RequestInit = {},
  timeout = 20_000,
): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(`/api${path}`, {
      ...options,
      credentials: "same-origin",
      signal: options.signal ?? AbortSignal.timeout(timeout),
      headers: { "X-AgentPlane-Client": "web", ...options.headers },
    });
  } catch (error) {
    if (options.signal?.aborted) throw error;
    throw new APIError(
      0,
      "Cannot reach AgentPlane. Your task may still be running; reconnecting will not resubmit it.",
    );
  }
  if (!response.ok) {
    const detail = (await response.text()).trim();
    const message =
      response.status === 429
        ? "Submission rate limit reached. Wait a few seconds, then try again."
        : response.status === 401
          ? "The server’s API key was rejected. Check the proxy configuration and restart the frontend."
          : response.status === 403
            ? "Access denied. Check the proxy origin and backend task ownership."
            : response.status === 404
              ? "Task or artifact not found for the configured account."
              : response.status >= 500
                ? `Backend unavailable or unable to finish this request. ${detail}`
                : detail || `Request failed (${response.status}).`;
    throw new APIError(
      response.status,
      message,
      response.headers.get("Retry-After"),
    );
  }
  return response;
}
const jsonHeaders = { "Content-Type": "application/json" };
const taskPath = (id: string) => `/tasks/${encodeURIComponent(id)}`;
export const api = {
  config: async (): Promise<AppConfig> => {
    const r = await fetch("/app-config.json", {
      signal: AbortSignal.timeout(10_000),
    });
    if (!r.ok) throw new Error("Unable to load frontend configuration.");
    return r.json();
  },
  health: async () => {
    await request("/healthz", {}, 5_000);
  },
  submit: async (
    prompt: string,
    mode: ExecutionMode,
    requires_upload: boolean,
    idempotencyKey: string,
  ): Promise<{ task_id: string; status: string }> =>
    (
      await request("/tasks", {
        method: "POST",
        headers: { ...jsonHeaders, "Idempotency-Key": idempotencyKey },
        body: JSON.stringify({ prompt, mode, requires_upload }),
      })
    ).json(),
  state: async (id: string): Promise<AgentState> =>
    (await request(taskPath(id))).json(),
  cancel: async (id: string) => {
    await request(`${taskPath(id)}/cancel`, { method: "POST" });
  },
  instruct: async (id: string, instruction: string) => {
    await request(`${taskPath(id)}/instructions`, {
      method: "POST",
      headers: jsonHeaders,
      body: JSON.stringify({ instruction }),
    });
  },
  upload: async (id: string, file: File) => {
    const body = new FormData();
    body.append("file", file);
    await request(`${taskPath(id)}/upload`, { method: "POST", body }, 60_000);
  },
  artifacts: async (id: string): Promise<Artifact[]> =>
    (await (await request(`${taskPath(id)}/artifacts`)).json()) ?? [],
  preview: async (id: string): Promise<{ preview_url: string }> =>
    (
      await request(`${taskPath(id)}/preview`, { method: "POST" }, 60_000)
    ).json(),
  stopPreview: async (id: string) => {
    await request(`${taskPath(id)}/preview`, { method: "DELETE" });
  },
  download: async (id: string, artifact: Artifact) => {
    const response = await request(
      `${taskPath(id)}/download?${new URLSearchParams({ path: artifact.path })}`,
      {},
      120_000,
    );
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = artifact.name;
    document.body.append(anchor);
    anchor.click();
    anchor.remove();
    setTimeout(() => URL.revokeObjectURL(url), 30_000);
  },
};
export const errorMessage = (error: unknown) =>
  error instanceof Error
    ? error.message
    : "Something went wrong. Please try again.";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, errorMessage } from "@/lib/api";
import { terminal, type TaskRecord, type ExecutionMode } from "@/lib/types";

const MAX_FILE_SIZE = 10 * 1024 * 1024 - 64 * 1024; // Leave room for multipart headers.
export function validateFile(file: File) {
  if (file.size > MAX_FILE_SIZE)
    throw new Error(
      "Choose a file smaller than 9.9 MiB; the backend limits the entire upload to 10 MiB.",
    );
  if (/[\\/]/.test(file.name) || [".", ".."].includes(file.name))
    throw new Error("This filename is not supported.");
}
export function useTasks(scope: string) {
  const storageKey = `agentplane:tasks:v1:${scope}`;
  const [tasks, setTasks] = useState<TaskRecord[]>(() => {
    try {
      const stored: unknown = JSON.parse(
        localStorage.getItem(storageKey) || "[]",
      );
      if (!Array.isArray(stored)) return [];
      return stored
        .filter(
          (t): t is TaskRecord =>
            t &&
            typeof t.id === "string" &&
            typeof t.prompt === "string" &&
            typeof t.submittedAt === "string" &&
            Array.isArray(t.observations),
        )
        .slice(0, 100);
    } catch {
      return [];
    }
  });
  const [storageError, setStorageError] = useState("");
  const [pollErrors, setPollErrors] = useState<Record<string, string>>({});
  const [uploadErrors, setUploadErrors] = useState<Record<string, string>>({});
  const [uploading, setUploading] = useState<Record<string, boolean>>({});
  const tasksRef = useRef(tasks);
  tasksRef.current = tasks;
  const files = useRef(new Map<string, File>());
  const uploadBusy = useRef(new Set<string>());
  const uploadAttempted = useRef(new Set<string>());
  const inFlight = useRef(new Set<string>());
  const [lastChecked, setLastChecked] = useState<Record<string, string>>({});
  useEffect(() => {
    try {
      localStorage.setItem(storageKey, JSON.stringify(tasks));
      setStorageError("");
    } catch {
      setStorageError(
        "Browser storage is unavailable or full. Task history is kept only for this session.",
      );
    }
  }, [tasks, storageKey]);

  const update = useCallback((id: string, patch: Partial<TaskRecord>) => {
    setTasks((prev) =>
      prev.map((task) => (task.id === id ? { ...task, ...patch } : task)),
    );
  }, []);
  const upload = useCallback(
    async (id: string, file: File) => {
      validateFile(file);
      if (uploadBusy.current.has(id)) return;
      files.current.set(id, file);
      uploadAttempted.current.add(id);
      uploadBusy.current.add(id);
      setUploading((prev) => ({ ...prev, [id]: true }));
      setUploadErrors((prev) => ({ ...prev, [id]: "" }));
      try {
        await api.upload(id, file);
        update(id, { uploadComplete: true, fileName: file.name });
        files.current.delete(id);
      } catch (error) {
        setUploadErrors((prev) => ({ ...prev, [id]: errorMessage(error) }));
      } finally {
        uploadBusy.current.delete(id);
        setUploading((prev) => ({ ...prev, [id]: false }));
      }
    },
    [update],
  );

  const refresh = useCallback(
    async (id: string) => {
      if (inFlight.current.has(id)) return;
      inFlight.current.add(id);
      try {
        const state = await api.state(id);
        setPollErrors((prev) => (prev[id] ? { ...prev, [id]: "" } : prev));
        const at = new Date().toISOString();
        setLastChecked((prev) => ({ ...prev, [id]: at }));
        setTasks((prev) =>
          prev.map((task) => {
            if (task.id !== id) return task;
            const last = task.observations.at(-1);
            const changed =
              !last ||
              last.status !== state.status ||
              last.iteration !== state.iteration ||
              last.tool !== state.current_tool;
            return {
              ...task,
              state,
              observations: changed
                ? [
                    ...task.observations,
                    {
                      at,
                      status: state.status,
                      iteration: state.iteration,
                      tool: state.current_tool,
                    },
                  ].slice(-80)
                : task.observations,
            };
          }),
        );
        const file = files.current.get(id);
        if (
          state.status === "WAITING_FOR_UPLOAD" &&
          file &&
          !uploadAttempted.current.has(id)
        )
          void upload(id, file);
        if (terminal(state.status)) files.current.delete(id);
      } catch (error) {
        setPollErrors((prev) => ({ ...prev, [id]: errorMessage(error) }));
      } finally {
        inFlight.current.delete(id);
      }
    },
    [upload],
  );
  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const tick = () => {
      if (stopped) return;
      for (const task of tasksRef.current) {
        if (!terminal(task.state?.status)) void refresh(task.id);
      }
      timer = setTimeout(tick, 1500);
    };
    tick();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [refresh]);

  const submit = async (
    prompt: string,
    mode: ExecutionMode,
    file: File | undefined,
    key: string,
  ) => {
    if (file) validateFile(file);
    const { task_id } = await api.submit(prompt, mode, Boolean(file), key);
    if (file) files.current.set(task_id, file);
    const task: TaskRecord = {
      id: task_id,
      prompt,
      mode,
      submittedAt: new Date().toISOString(),
      requiresUpload: Boolean(file),
      fileName: file?.name,
      observations: [],
    };
    setTasks((prev) =>
      prev.some((t) => t.id === task_id) ? prev : [task, ...prev],
    );
    void refresh(task_id);
    return task_id;
  };
  return {
    tasks,
    submit,
    refresh,
    upload,
    pollErrors,
    uploadErrors,
    uploading,
    lastChecked,
    storageError,
  };
}

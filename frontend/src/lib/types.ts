export type ExecutionMode = "builder" | "read_only";
export type AgentStatus =
  | "PENDING"
  | "PROVISIONING"
  | "WAITING_FOR_UPLOAD"
  | "RUNNING"
  | "CLEANING_UP"
  | "COMPLETED"
  | "FAILED"
  | "CANCELLED";
export type Artifact = {
  name: string;
  path: string;
  description: string;
  size: number;
};
export type AgentState = {
  status: AgentStatus;
  iteration: number;
  current_tool: string;
  error?: string;
  result?: string;
  total_tokens: number;
  artifacts: Artifact[] | null;
  workspace_name: string;
};
export type Observation = {
  at: string;
  status: AgentStatus;
  iteration: number;
  tool: string;
};
export type TaskRecord = {
  id: string;
  prompt: string;
  mode: ExecutionMode;
  submittedAt: string;
  requiresUpload: boolean;
  fileName?: string;
  uploadComplete?: boolean;
  state?: AgentState;
  observations: Observation[];
};
export type ServiceID = "grafana" | "temporal" | "jaeger" | "prometheus";
export type AppConfig = {
  historyScope: string;
  services: { id: ServiceID; name: string; url: string }[];
};
export const terminal = (status?: AgentStatus) =>
  status !== undefined && ["COMPLETED", "FAILED", "CANCELLED"].includes(status);
export const statusLabels: Record<AgentStatus, string> = {
  PENDING: "Pending",
  PROVISIONING: "Provisioning",
  WAITING_FOR_UPLOAD: "Waiting for upload",
  RUNNING: "Running",
  CLEANING_UP: "Cleaning up",
  COMPLETED: "Completed",
  FAILED: "Failed",
  CANCELLED: "Cancelled",
};

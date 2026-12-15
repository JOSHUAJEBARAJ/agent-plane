import { cn } from "@/lib/utils";
import { statusLabels, terminal, type AgentStatus } from "@/lib/types";

export function StatusBadge({
  status,
  compact = false,
}: {
  status?: AgentStatus;
  compact?: boolean;
}) {
  const value = status ?? "PENDING";
  return (
    <span
      className={cn(
        "status-badge",
        `status-${value.toLowerCase()}`,
        compact && "status-compact",
      )}
    >
      <span
        className={cn("status-dot", !terminal(value) && "status-dot-active")}
      />
      {!compact && (status ? statusLabels[value] || value : "Awaiting state")}
    </span>
  );
}

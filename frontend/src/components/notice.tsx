import { AlertCircle, CheckCircle2 } from "lucide-react";
import { cn } from "@/lib/utils";
export function Notice({
  children,
  success = false,
}: {
  children: React.ReactNode;
  success?: boolean;
}) {
  const Icon = success ? CheckCircle2 : AlertCircle;
  return (
    <div
      role={success ? "status" : "alert"}
      className={cn("notice", success && "notice-success")}
    >
      <Icon size={16} />
      <div>{children}</div>
    </div>
  );
}

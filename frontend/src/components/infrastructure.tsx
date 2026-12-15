import {
  Activity,
  ArrowUpRight,
  ChartNoAxesCombined,
  GitBranch,
  Layers3,
  Radio,
  ShieldCheck,
} from "lucide-react";
import type { AppConfig, ServiceID } from "@/lib/types";
import { Button } from "./ui/button";
const descriptions: Record<
  ServiceID,
  { icon: typeof Activity; label: string; description: string; detail: string }
> = {
  grafana: {
    icon: ChartNoAxesCombined,
    label: "METRICS & DASHBOARDS",
    description: "The bigger picture.",
    detail:
      "Explore agent execution, LLM and tool usage, API traffic, and latency in the provisioned dashboards.",
  },
  temporal: {
    icon: Layers3,
    label: "DURABLE EXECUTION",
    description: "Every workflow, accounted for.",
    detail:
      "Inspect workflow history, activity attempts, signals, cancellations, and recovery after worker restarts.",
  },
  jaeger: {
    icon: GitBranch,
    label: "DISTRIBUTED TRACING",
    description: "Follow the execution.",
    detail:
      "Trace requests across the API, Temporal worker, LLM calls, and tool activities to understand timing and failures.",
  },
  prometheus: {
    icon: Radio,
    label: "METRIC COLLECTION",
    description: "Go straight to the source.",
    detail:
      "Query the actual metrics collected from the API and worker, and check the health of scrape targets.",
  },
};
export function Infrastructure({
  config,
  health,
}: {
  config: AppConfig;
  health: string;
}) {
  return (
    <div className="infrastructure page-enter">
      <div className="eyebrow">
        <Activity size={14} /> UNDER THE HOOD
      </div>
      <h1>
        Built to be <span>observable.</span>
      </h1>
      <p className="infrastructure-intro">
        Real workflows. Real infrastructure. A clear view into everything your
        agents do.
      </p>
      <div className="infrastructure-banner">
        <ShieldCheck size={20} />
        <div>
          <strong>Your local execution stack</strong>
          <span>
            Open a service to inspect its live data. Dashboards are served by
            the infrastructure itself.
          </span>
        </div>
        <span className="infrastructure-api">
          <i
            className={`connection-dot ${health === "online" ? "connection-online" : ""}`}
          />
          API {health}
        </span>
      </div>
      <div className="infrastructure-grid">
        {config.services.map((service) => {
          const {
            icon: Icon,
            label,
            description,
            detail,
          } = descriptions[service.id];
          return (
            <a
              className={`infrastructure-card infrastructure-${service.id}`}
              key={service.id}
              href={service.url}
              target="_blank"
              rel="noopener noreferrer"
            >
              <div className="infrastructure-card-top">
                <span className="infra-icon">
                  <Icon size={25} strokeWidth={1.5} />
                </span>
                <ArrowUpRight size={18} />
              </div>
              <span className="eyebrow">{label}</span>
              <h2>{service.name}</h2>
              <h3>{description}</h3>
              <p>{detail}</p>
              <div className="infrastructure-card-footer">
                <code>{service.url}</code>
                <Button asChild variant="ghost" size="sm">
                  <span>
                    Open service <ArrowUpRight size={13} />
                  </span>
                </Button>
              </div>
            </a>
          );
        })}
      </div>
      <p className="infrastructure-note">
        Links are configurable through the frontend server environment. Service
        availability is verified when you open each tool; this page does not
        simulate metrics or service health.
      </p>
    </div>
  );
}

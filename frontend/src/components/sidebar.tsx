import {
  Activity,
  ArrowUpRight,
  ChevronLeft,
  ChevronRight,
  PanelLeftClose,
  Plus,
  Send,
  Terminal,
  X,
} from "lucide-react";
import { Button } from "./ui/button";
import { StatusBadge } from "./status-badge";
import { cn } from "@/lib/utils";
import { terminal, type TaskRecord } from "@/lib/types";

export function Sidebar({
  tasks,
  selected,
  page,
  collapsed,
  open,
  onToggle,
  onClose,
  onNavigate,
  health,
}: {
  tasks: TaskRecord[];
  selected: string;
  page: string;
  collapsed: boolean;
  open: boolean;
  onToggle: () => void;
  onClose: () => void;
  onNavigate: (path: string) => void;
  health: string;
}) {
  const navigate = (path: string) => {
    onNavigate(path);
    onClose();
  };
  const active = tasks.filter((t) => !terminal(t.state?.status)).length;
  return (
    <>
      {open && (
        <button
          className="sidebar-backdrop"
          aria-label="Close navigation"
          onClick={onClose}
        />
      )}
      <aside
        className={cn(
          "sidebar",
          collapsed && "sidebar-collapsed",
          open && "sidebar-open",
        )}
      >
        <div className="sidebar-brand">
          <button
            onClick={() => navigate("/")}
            className="brand"
            aria-label="AgentPlane home"
          >
            <span className="brand-mark">
              <Send size={20} strokeWidth={1.7} />
            </span>
            <span className="sidebar-label">
              AgentPlane<span className="brand-period">.</span>
            </span>
          </button>
          <button
            className="mobile-close icon-button"
            onClick={onClose}
            aria-label="Close sidebar"
          >
            <X size={18} />
          </button>
          <button
            className="desktop-collapse icon-button"
            onClick={onToggle}
            aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
          >
            {collapsed ? (
              <ChevronRight size={17} />
            ) : (
              <PanelLeftClose size={17} />
            )}
          </button>
        </div>
        <div className="sidebar-main">
          <Button
            className="new-task-button"
            variant="outline"
            onClick={() => navigate("/")}
            title="New task"
          >
            <Plus size={16} />
            <span className="sidebar-label">New task</span>
            <kbd className="sidebar-label">N</kbd>
          </Button>
          <button
            className={cn(
              "nav-item",
              page === "infrastructure" && "nav-item-active",
            )}
            onClick={() => navigate("/infrastructure")}
            title="Infrastructure"
          >
            <Activity size={17} />
            <span className="sidebar-label">Infrastructure</span>
            <ArrowUpRight size={14} className="sidebar-label ml-auto" />
          </button>
          <div className="history-heading sidebar-label">
            <span>YOUR TASKS</span>
            <span>{tasks.length}</span>
          </div>
          <div className="task-history" aria-label="Task history">
            {tasks.length === 0 && (
              <div className="history-empty sidebar-label">
                A little space for big ideas.
                <br />
                <span>Your tasks will appear here.</span>
              </div>
            )}
            {tasks.map((task) => (
              <button
                key={task.id}
                title={task.prompt}
                className={cn(
                  "history-item",
                  selected === task.id && "history-item-selected",
                )}
                onClick={() => navigate(`/tasks/${task.id}`)}
              >
                <StatusBadge status={task.state?.status} compact />
                <span className="history-copy sidebar-label">
                  <span className="history-title">{task.prompt}</span>
                  <span className="history-meta">
                    {task.state?.status?.replaceAll("_", " ").toLowerCase() ||
                      "accepted"}
                    <span>·</span>
                    <time dateTime={task.submittedAt}>
                      {new Date(task.submittedAt).toLocaleTimeString([], {
                        hour: "2-digit",
                        minute: "2-digit",
                      })}
                    </time>
                  </span>
                </span>
              </button>
            ))}
          </div>
        </div>
        <div className="sidebar-footer">
          <div className="local-workspace">
            <div className="workspace-icon">
              <Terminal size={16} />
            </div>
            <div className="sidebar-label">
              <strong>Local workspace</strong>
              <span>
                {active} active {active === 1 ? "agent" : "agents"}
              </span>
            </div>
            <span
              className={cn(
                "connection-dot sidebar-label",
                health === "online" && "connection-online",
              )}
              title={`API ${health}`}
            />
          </div>
          <div className="sidebar-bottom sidebar-label">
            <span>Powered by Temporal</span>
            <ChevronLeft size={13} />
          </div>
        </div>
      </aside>
    </>
  );
}

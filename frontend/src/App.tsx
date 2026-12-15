import { useEffect, useState } from "react";
import { ArrowUpRight, CircleHelp, Loader2, Menu, Send } from "lucide-react";
import { api, errorMessage } from "./lib/api";
import { terminal, type AppConfig } from "./lib/types";
import { useTasks } from "./hooks/use-tasks";
import { Sidebar } from "./components/sidebar";
import { Composer } from "./components/composer";
import { Workspace } from "./components/workspace";
import { Infrastructure } from "./components/infrastructure";
import { Notice } from "./components/notice";
import { Button } from "./components/ui/button";

export default function App() {
  const [config, setConfig] = useState<AppConfig>();
  const [error, setError] = useState("");
  const load = () => {
    setError("");
    api
      .config()
      .then(setConfig)
      .catch((error) => setError(errorMessage(error)));
  };
  useEffect(load, []);
  if (!config)
    return (
      <div className="boot-screen">
        <span className="brand-mark">
          <Send size={23} />
        </span>
        {error ? (
          <>
            <Notice>{error}</Notice>
            <Button variant="outline" onClick={load}>
              Retry connection
            </Button>
          </>
        ) : (
          <>
            <Loader2 className="animate-spin" size={19} />
            <p>Opening your workspace…</p>
          </>
        )}
      </div>
    );
  return <Application key={config.historyScope} config={config} />;
}
function Application({ config }: { config: AppConfig }) {
  const store = useTasks(config.historyScope);
  const [path, setPath] = useState(window.location.hash.slice(1) || "/");
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [health, setHealth] = useState("checking");
  const selectedID = path.startsWith("/tasks/") ? path.slice(7) : "";
  const selected = store.tasks.find((t) => t.id === selectedID);
  const page =
    path === "/infrastructure"
      ? "infrastructure"
      : selectedID
        ? "task"
        : "home";
  const navigate = (next: string) => {
    window.location.hash = next;
    setPath(next);
  };
  useEffect(() => {
    const onChange = () => setPath(window.location.hash.slice(1) || "/");
    const onKey = (e: KeyboardEvent) => {
      if (
        e.key.toLowerCase() === "n" &&
        !e.metaKey &&
        !e.ctrlKey &&
        !e.altKey &&
        !(
          e.target instanceof HTMLElement &&
          (["INPUT", "TEXTAREA", "SELECT"].includes(e.target.tagName) ||
            e.target.isContentEditable)
        )
      ) {
        e.preventDefault();
        window.location.hash = "/";
      }
    };
    window.addEventListener("hashchange", onChange);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("hashchange", onChange);
      window.removeEventListener("keydown", onKey);
    };
  }, []);
  useEffect(() => {
    let alive = true;
    const check = async () => {
      try {
        await api.health();
        if (alive) setHealth("online");
      } catch {
        if (alive) setHealth("offline");
      }
    };
    void check();
    const timer = setInterval(() => void check(), 15_000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, []);
  useEffect(() => {
    document.title = selected
      ? `${selected.prompt.slice(0, 50)} — AgentPlane`
      : page === "infrastructure"
        ? "Infrastructure — AgentPlane"
        : "AgentPlane — Agent workspace";
  }, [page, selected?.prompt]);
  const temporal = config.services.find((s) => s.id === "temporal");
  return (
    <div className="app-shell">
      <Sidebar
        tasks={store.tasks}
        selected={selectedID}
        page={page}
        collapsed={collapsed}
        open={mobileOpen}
        onToggle={() => setCollapsed((v) => !v)}
        onClose={() => setMobileOpen(false)}
        onNavigate={navigate}
        health={health}
      />
      <div className="main-shell">
        <header className="topbar">
          <div className="topbar-left">
            <button
              className="mobile-menu icon-button"
              onClick={() => setMobileOpen(true)}
              aria-label="Open navigation"
            >
              <Menu size={20} />
            </button>
            <span>Workspace</span>
            <span className="topbar-slash">/</span>
            <strong>
              {page === "home"
                ? "New task"
                : page === "infrastructure"
                  ? "Infrastructure"
                  : "Agent execution"}
            </strong>
          </div>
          <div className="topbar-right">
            <span className="environment-chip">
              <span
                className={`connection-dot ${health === "online" ? "connection-online" : ""}`}
              />
              {health === "online"
                ? "Local environment"
                : health === "checking"
                  ? "Connecting"
                  : "API unavailable"}
            </span>
            <a
              href={temporal?.url}
              target="_blank"
              rel="noopener noreferrer"
              title="Open Temporal UI"
              aria-label="Open Temporal UI"
            >
              <CircleHelp size={17} />
            </a>
          </div>
        </header>
        <main>
          {store.storageError && (
            <div className="global-notice">
              <Notice>{store.storageError}</Notice>
            </div>
          )}
          {health === "offline" && (
            <div className="global-notice">
              <Notice>
                The backend health endpoint is unreachable. Check Docker
                services; task monitoring will retry automatically.
              </Notice>
            </div>
          )}
          {page === "home" ? (
            <Composer
              submit={async (...args) => {
                const id = await store.submit(...args);
                navigate(`/tasks/${id}`);
                return id;
              }}
              activeCount={
                store.tasks.filter((t) => !terminal(t.state?.status)).length
              }
            />
          ) : page === "infrastructure" ? (
            <Infrastructure config={config} health={health} />
          ) : selected ? (
            <Workspace
              key={selected.id}
              task={selected}
              refresh={store.refresh}
              upload={store.upload}
              pollError={store.pollErrors[selected.id]}
              uploadError={store.uploadErrors[selected.id]}
              uploading={store.uploading[selected.id]}
              lastChecked={store.lastChecked[selected.id]}
            />
          ) : (
            <div className="empty-state">
              <h1>This task isn’t in your local history.</h1>
              <p>
                The backend has no task-list endpoint. This browser only knows
                tasks submitted here with the current proxy account.
              </p>
              <Button onClick={() => navigate("/")}>Create a task</Button>
            </div>
          )}
        </main>
        <footer className="app-footer">
          <span>
            <span className="footer-mark">A</span> Built for work that goes
            beyond a chat.
          </span>
          <button onClick={() => navigate("/infrastructure")}>
            Explore the stack <ArrowUpRight size={13} />
          </button>
        </footer>
      </div>
    </div>
  );
}

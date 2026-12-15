import { readFileSync, existsSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { createHash } from "node:crypto";
import { parse } from "dotenv";

export const root = fileURLToPath(new URL("../", import.meta.url));
const readEnv = (path) => (existsSync(path) ? parse(readFileSync(path)) : {});

export function loadConfig() {
  const env = {
    ...readEnv(new URL("../../.env", import.meta.url)),
    ...readEnv(new URL("../.env", import.meta.url)),
    ...process.env,
  };
  const users = (env.AGENTPLANE_API_KEYS || "").split(",").filter(Boolean);
  const apiKey =
    env.AGENTPLANE_API_KEY ||
    (users.length === 1 ? users[0].slice(users[0].indexOf(":") + 1) : "");
  if (!apiKey)
    throw new Error(
      "Set AGENTPLANE_API_KEY server-side, or configure one user in the root .env AGENTPLANE_API_KEYS.",
    );
  const apiURL = new URL(env.AGENTPLANE_API_URL || "http://127.0.0.1:8080");
  if (
    !["http:", "https:"].includes(apiURL.protocol) ||
    apiURL.username ||
    apiURL.password ||
    apiURL.pathname !== "/" ||
    apiURL.search ||
    apiURL.hash
  ) {
    throw new Error(
      "AGENTPLANE_API_URL must be an HTTP(S) origin without a path or credentials.",
    );
  }
  const services = [
    ["grafana", "Grafana", env.GRAFANA_URL || "http://localhost:3000"],
    ["temporal", "Temporal", env.TEMPORAL_UI_URL || "http://localhost:8233"],
    ["jaeger", "Jaeger", env.JAEGER_URL || "http://localhost:16686"],
    ["prometheus", "Prometheus", env.PROMETHEUS_URL || "http://localhost:9090"],
  ].map(([id, name, url]) => {
    if (!["http:", "https:"].includes(new URL(url).protocol))
      throw new Error(`Invalid ${name} URL`);
    return { id, name, url };
  });
  return {
    apiKey,
    apiURL,
    host: env.FRONTEND_HOST || "127.0.0.1",
    port: Number(
      env.FRONTEND_PORT || (process.argv.includes("--dev") ? 5173 : 4173),
    ),
    allowedHosts: [
      "localhost",
      "127.0.0.1",
      "[::1]",
      ...(env.FRONTEND_ALLOWED_HOSTS || "").split(",").filter(Boolean),
    ],
    publicConfig: {
      services,
      historyScope: createHash("sha256")
        .update(`${apiURL.origin}:${apiKey}`)
        .digest("hex")
        .slice(0, 16),
    },
  };
}

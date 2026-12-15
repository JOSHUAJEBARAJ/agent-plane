import http from "node:http";
import { createReadStream, existsSync, statSync } from "node:fs";
import { resolve, extname, sep } from "node:path";
import { loadConfig, root } from "./config.mjs";
import { proxyRequest, trustedRequest } from "./proxy.mjs";

const config = loadConfig();
const development = process.argv.includes("--dev");
const dist = resolve(root, "dist");
if (!development && !existsSync(resolve(dist, "index.html")))
  throw new Error("Run npm run build before npm start.");
let vite;
const server = http.createServer(async (req, res) => {
  res.setHeader("X-Content-Type-Options", "nosniff");
  res.setHeader("Referrer-Policy", "no-referrer");
  res.setHeader("X-Frame-Options", "DENY");
  res.setHeader("Cache-Control", "no-store");
  if (!trustedRequest(req, config.allowedHosts)) {
    res.writeHead(403).end("Untrusted request origin or hostname");
    return;
  }
  const url = new URL(req.url, "http://localhost");
  if (url.pathname.split("/").some((segment) => segment.startsWith("."))) {
    res.writeHead(404).end("Not found");
    return;
  }
  if (url.pathname.startsWith("/api/")) return proxyRequest(req, res, config);
  if (url.pathname === "/app-config.json" && req.method === "GET") {
    res
      .writeHead(200, { "Content-Type": "application/json" })
      .end(JSON.stringify(config.publicConfig));
    return;
  }
  if (development) return vite.middlewares(req, res);
  if (!["GET", "HEAD"].includes(req.method))
    return res.writeHead(405).end("Method not allowed");
  let path;
  try {
    path = resolve(dist, "." + decodeURIComponent(url.pathname));
  } catch {
    return res.writeHead(400).end("Invalid path");
  }
  if (!path.startsWith(dist + sep) && path !== dist)
    return res.writeHead(403).end("Forbidden");
  if (!existsSync(path) || !statSync(path).isFile()) {
    // Only application navigation receives the SPA fallback, never server files.
    if (extname(url.pathname)) return res.writeHead(404).end("Not found");
    path = resolve(dist, "index.html");
  }
  const types = {
    ".html": "text/html",
    ".js": "text/javascript",
    ".css": "text/css",
    ".svg": "image/svg+xml",
    ".json": "application/json",
    ".woff2": "font/woff2",
  };
  res.setHeader(
    "Content-Type",
    types[extname(path)] || "application/octet-stream",
  );
  if (req.method === "HEAD") return res.end();
  createReadStream(path)
    .on("error", () => res.destroy())
    .pipe(res);
});
if (development) {
  const { createServer } = await import("vite");
  vite = await createServer({
    root,
    server: {
      middlewareMode: true,
      ws: { server },
      watch: { usePolling: process.env.FRONTEND_POLLING === "1" },
    },
    appType: "spa",
  });
}
server.listen(config.port, config.host, () =>
  console.log(
    `AgentPlane UI: http://${config.host}:${config.port} (${development ? "development" : "production"})`,
  ),
);
for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, async () => {
    await vite?.close();
    server.close(() => process.exit(0));
  });
}

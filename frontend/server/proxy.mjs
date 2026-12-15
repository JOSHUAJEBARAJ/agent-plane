import http from "node:http";
import https from "node:https";

export function allowedRoute(method, path) {
  if (path === "/healthz") return method === "GET";
  if (path === "/tasks") return method === "POST";
  return (
    (/^\/tasks\/[a-zA-Z0-9_-]+$/.test(path) && method === "GET") ||
    (/^\/tasks\/[a-zA-Z0-9_-]+\/(cancel|instructions|upload)$/.test(path) &&
      method === "POST") ||
    (/^\/tasks\/[a-zA-Z0-9_-]+\/(artifacts|download)$/.test(path) &&
      method === "GET") ||
    (/^\/tasks\/[a-zA-Z0-9_-]+\/preview$/.test(path) &&
      ["POST", "DELETE"].includes(method))
  );
}

export function trustedRequest(req, allowedHosts) {
  try {
    const host = req.headers.host;
    const hostURL = new URL(`http://${host}`);
    if (!host || !allowedHosts.includes(hostURL.hostname)) return false;
    if (req.headers["sec-fetch-site"] === "cross-site") return false;
    if (
      req.headers.origin &&
      ![`http://${host}`, `https://${host}`].includes(req.headers.origin)
    )
      return false;
    return true;
  } catch {
    return false;
  }
}

export function proxyRequest(req, res, config) {
  const incoming = new URL(req.url, "http://localhost");
  const path = incoming.pathname.slice(4);
  if (!allowedRoute(req.method, path)) {
    res.writeHead(404).end("Unknown API route");
    return;
  }
  // A custom header prevents cross-origin forms, fetches and navigations from
  // borrowing the local server's credential. No CORS headers are granted.
  if (req.headers["x-agentplane-client"] !== "web") {
    res.writeHead(403).end("Same-origin API client required");
    return;
  }
  const headers = { authorization: `Bearer ${config.apiKey}` };
  for (const name of ["content-type", "content-length", "idempotency-key"]) {
    if (req.headers[name]) headers[name] = req.headers[name];
  }
  const target = new URL(path + incoming.search, config.apiURL);
  const upstream = (target.protocol === "https:" ? https : http).request(
    target,
    {
      method: req.method,
      headers,
      timeout: 125_000,
    },
    (response) => {
      for (const name of [
        "content-type",
        "content-disposition",
        "content-length",
        "retry-after",
      ]) {
        if (response.headers[name]) res.setHeader(name, response.headers[name]);
      }
      res.writeHead(response.statusCode || 502);
      response.on("error", () => res.destroy());
      response.pipe(res);
    },
  );
  upstream.on("timeout", () => upstream.destroy(new Error("Upstream timeout")));
  upstream.on("error", () => {
    if (!res.headersSent)
      res
        .writeHead(502, { "Content-Type": "text/plain" })
        .end(
          "AgentPlane API is unavailable. Check that the backend is running.",
        );
    else res.destroy();
  });
  req.on("aborted", () => upstream.destroy());
  res.on("close", () => {
    if (!res.writableEnded) upstream.destroy();
  });
  req.pipe(upstream);
}

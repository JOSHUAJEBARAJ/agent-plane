import { test } from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { once } from "node:events";
import { allowedRoute, trustedRequest, proxyRequest } from "./proxy.mjs";

const hosts = ["localhost", "127.0.0.1", "[::1]"];
test("proxy rejects cross-origin and untrusted host requests", () => {
  assert.equal(
    trustedRequest(
      {
        headers: {
          host: "localhost:4173",
          origin: "http://localhost:4173",
          "sec-fetch-site": "same-origin",
        },
      },
      hosts,
    ),
    true,
  );
  assert.equal(
    trustedRequest(
      {
        headers: { host: "localhost:4173", origin: "https://attacker.invalid" },
      },
      hosts,
    ),
    false,
  );
  assert.equal(
    trustedRequest({ headers: { host: "attacker.invalid" } }, hosts),
    false,
  );
  assert.equal(
    trustedRequest(
      { headers: { host: "localhost:4173", "sec-fetch-site": "cross-site" } },
      hosts,
    ),
    false,
  );
  assert.equal(trustedRequest({ headers: {} }, hosts), false);
});
test("only implemented backend endpoints and methods are forwarded", () => {
  for (const [method, path] of [
    ["GET", "/healthz"],
    ["POST", "/tasks"],
    ["GET", "/tasks/task-1"],
    ["POST", "/tasks/task-1/upload"],
    ["GET", "/tasks/task-1/download"],
    ["POST", "/tasks/task-1/instructions"],
    ["POST", "/tasks/task-1/cancel"],
    ["GET", "/tasks/task-1/artifacts"],
    ["POST", "/tasks/task-1/preview"],
    ["DELETE", "/tasks/task-1/preview"],
  ])
    assert.equal(allowedRoute(method, path), true, `${method} ${path}`);
  for (const [method, path] of [
    ["GET", "/tasks"],
    ["DELETE", "/tasks/task-1"],
    ["POST", "/healthz"],
    ["GET", "//evil.invalid/"],
    ["GET", "/metrics"],
    ["GET", "/tasks/task-1/../download"],
  ])
    assert.equal(
      Boolean(allowedRoute(method, path)),
      false,
      `${method} ${path}`,
    );
});
test("proxy injects server credential, preserves downloads, and guards browser requests", async (t) => {
  const upstream = http.createServer((req, res) => {
    assert.equal(req.headers.authorization, "Bearer server-only-test-key");
    assert.equal(
      req.url,
      "/tasks/task-1/download?path=%2Fworkspace%2Fresult.txt",
    );
    res.writeHead(200, {
      "Content-Type": "application/octet-stream",
      "Content-Disposition": 'attachment; filename="result.txt"',
    });
    res.end("391");
  });
  upstream.listen(0, "127.0.0.1");
  await once(upstream, "listening");
  t.after(() => new Promise((done) => upstream.close(done)));
  const proxy = http.createServer((req, res) =>
    proxyRequest(req, res, {
      apiKey: "server-only-test-key",
      apiURL: new URL(`http://127.0.0.1:${upstream.address().port}`),
    }),
  );
  proxy.listen(0, "127.0.0.1");
  await once(proxy, "listening");
  t.after(() => new Promise((done) => proxy.close(done)));
  const url = `http://127.0.0.1:${proxy.address().port}/api/tasks/task-1/download?path=%2Fworkspace%2Fresult.txt`;
  assert.equal((await fetch(url)).status, 403);
  const response = await fetch(url, {
    headers: {
      "X-AgentPlane-Client": "web",
      authorization: "Bearer browser-supplied-key",
    },
  });
  assert.equal(response.status, 200);
  assert.match(response.headers.get("content-disposition"), /result.txt/);
  assert.equal(await response.text(), "391");
});

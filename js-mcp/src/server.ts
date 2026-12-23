// Donna JavaScript MCP server. Streamable HTTP on /mcp, health on /health.
import { spawn } from "node:child_process";
import { readFileSync } from "node:fs";
import { createServer, type IncomingMessage } from "node:http";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { parse as parseYAML } from "yaml";
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StreamableHTTPServerTransport } from "@modelcontextprotocol/sdk/server/streamableHttp.js";
import { z } from "zod";
import { bundleScript } from "./bundle.js";
import { listPackages } from "./packages.js";

type Options = {
  listen: string;
  timeoutMs: number;
  memoryBytes: number;
  maxOutputBytes: number;
};

type EvalReply = {
  text?: unknown;
  error?: unknown;
};

type JsConfig = {
  js?: {
    timeout?: unknown;
    memory_bytes?: unknown;
    max_output_bytes?: unknown;
  };
};

const distDir = dirname(fileURLToPath(import.meta.url));
const root = join(distDir, "..");
const evalFile = join(distDir, "eval.js");

const defaults: Options = {
  listen: "127.0.0.1:8091",
  timeoutMs: 2000,
  memoryBytes: 128 << 20,
  maxOutputBytes: 64 << 10,
};

const opts = loadOptions(process.argv.slice(2));

const httpServer = createServer(async (req, res) => {
  const url = new URL(req.url ?? "/", "http://js.local");

  if (req.method === "GET" && url.pathname === "/health") {
    res.writeHead(200, { "content-type": "application/json" });
    res.end(JSON.stringify({ status: "ok" }));
    return;
  }

  if (url.pathname !== "/mcp") {
    res.writeHead(404).end();
    return;
  }

  if (req.method === "GET" || req.method === "DELETE") {
    res.writeHead(405, { "content-type": "application/json" });
    res.end(
      JSON.stringify({
        jsonrpc: "2.0",
        error: { code: -32000, message: "Method not allowed." },
        id: null,
      }),
    );
    return;
  }

  const server = mcpServer();
  try {
    const transport = new StreamableHTTPServerTransport({
      sessionIdGenerator: undefined,
    });
    await server.connect(transport);
    const body = req.method === "POST" ? await readJSON(req) : undefined;
    await transport.handleRequest(req, res, body);
    res.on("close", () => {
      transport.close();
      server.close();
    });
  } catch (err) {
    console.error("mcp request failed", err);
    if (!res.headersSent) {
      res.writeHead(500, { "content-type": "application/json" });
      res.end(
        JSON.stringify({
          jsonrpc: "2.0",
          error: { code: -32603, message: "Internal server error" },
          id: null,
        }),
      );
    }
  }
});

const { host, port } = splitListen(opts.listen);
httpServer.listen(port, host, () => {
  console.error(`js mcp listening on http://${host}:${port}/mcp`);
});

function mcpServer(): McpServer {
  const server = new McpServer({ name: "js", version: "0.0.1" });
  server.registerTool(
    "packages",
    {
      description: "List the packages a script can import. Call this before writing imports.",
    },
    async () => ({
      content: [{ type: "text", text: JSON.stringify(listPackages(root), null, 2) }],
    }),
  );
  server.registerTool(
    "run",
    {
      description:
        "Run sandboxed JavaScript and return the script's result. " +
        "There is no network, filesystem, environment or host API. " +
        "Call packages first, then import from those packages. " +
        "Put any values the script needs in the script. " +
        "Return the value you want, or print it with console.log.",
      inputSchema: {
        script: z.string().describe("JavaScript to evaluate. Import from the packages listed by packages. Return the value the agent should see. Put any values the script needs in the script."),
      },
    },
    async ({ script }) => {
      try {
        const text = await runScript(script);
        return { content: [{ type: "text", text }] };
      } catch (err) {
        const message = err instanceof Error ? err.message : String(err);
        return { isError: true, content: [{ type: "text", text: message }] };
      }
    },
  );
  return server;
}

async function runScript(script: string): Promise<string> {
  const bundled = await bundleScript(script, root);
  return evalBundled(bundled);
}

function evalBundled(script: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const heapMb = Math.max(16, Math.ceil(opts.memoryBytes / (1 << 20)));
    const child = spawn(
      process.execPath,
      [
        "--permission",
        "--allow-addons",
        "--no-node-snapshot",
        `--allow-fs-read=${root}`,
        "--allow-fs-read=/etc/alpine-release",
        `--max-old-space-size=${heapMb}`,
        evalFile,
      ],
      {
        cwd: root,
        env: { TZ: "UTC", NODE_NO_WARNINGS: "1" },
        stdio: ["pipe", "pipe", "pipe"],
      },
    );

    let stdout = "";
    let stderr = "";
    let settled = false;

    const timer = setTimeout(() => {
      child.kill("SIGKILL");
      finish(reject, new Error("time limit exceeded"));
    }, opts.timeoutMs);

    child.stdout.setEncoding("utf8");
    child.stderr.setEncoding("utf8");
    child.stdout.on("data", (chunk: string) => {
      stdout += chunk;
    });
    child.stderr.on("data", (chunk: string) => {
      stderr += chunk;
    });

    child.on("error", (err) => {
      finish(reject, err);
    });

    child.on("close", (code, signal) => {
      if (settled) {
        return;
      }

      const parsed = parseReply(stdout);
      if (typeof parsed?.error === "string") {
        finish(reject, new Error(parsed.error));
        return;
      }

      if (parsed && typeof parsed.text === "string") {
        finish(resolve, parsed.text);
        return;
      }

      if (signal === "SIGKILL" || /heap|memory|allocation failed/i.test(stderr)) {
        finish(reject, new Error("memory limit exceeded"));
        return;
      }

      const detail = stderr.trim() || `evaluator exited ${code}`;
      finish(reject, new Error(detail));
    });

    child.stdin.end(
      JSON.stringify({
        script,
        maxOutputBytes: opts.maxOutputBytes,
        memoryBytes: opts.memoryBytes,
        timeoutMs: opts.timeoutMs,
      }),
    );

    function finish(fn: (value: never) => void, value: string | Error): void {
      if (settled) {
        return;
      }

      settled = true;
      clearTimeout(timer);
      fn(value as never);
    }
  });
}

function parseReply(stdout: string): EvalReply | null {
  const line = stdout.trim();
  if (!line) {
    return null;
  }

  try {
    return JSON.parse(line) as EvalReply;
  } catch {
    return null;
  }
}

function loadOptions(args: string[]): Options {
  const out = { ...defaults };

  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    const next = args[i + 1];
    switch (arg) {
      case "--listen":
        out.listen = requiredArg(arg, next);
        i++;
        break;
      case "--timeout-ms":
        out.timeoutMs = Number(requiredArg(arg, next));
        i++;
        break;
      case "--memory-bytes":
        out.memoryBytes = Number(requiredArg(arg, next));
        i++;
        break;
      case "--max-output-bytes":
        out.maxOutputBytes = Number(requiredArg(arg, next));
        i++;
        break;
      case "--config":
        applyConfig(out, requiredArg(arg, next));
        i++;
        break;
      default:
        throw new Error(`unknown argument ${arg}`);
    }
  }

  if (process.env.JS_LISTEN) {
    out.listen = process.env.JS_LISTEN;
  }

  return out;
}

function requiredArg(flag: string, value: string | undefined): string {
  if (value === undefined) {
    throw new Error(`${flag} needs a value`);
  }

  return value;
}

function applyConfig(out: Options, path: string): void {
  const raw = (parseYAML(readFileSync(path, "utf8")) ?? {}) as JsConfig;
  const js = raw.js ?? {};
  if (js.timeout) {
    out.timeoutMs = parseDurationMs(String(js.timeout));
  }

  if (js.memory_bytes) {
    out.memoryBytes = Number(js.memory_bytes);
  }

  if (js.max_output_bytes) {
    out.maxOutputBytes = Number(js.max_output_bytes);
  }
}

function parseDurationMs(text: string): number {
  const match = /^(\d+(?:\.\d+)?)(ms|s|m|h)$/.exec(text.trim());
  if (!match) {
    throw new Error(`invalid duration ${text}`);
  }

  const n = Number(match[1]);
  switch (match[2]) {
    case "ms":
      return n;
    case "s":
      return n * 1000;
    case "m":
      return n * 60 * 1000;
    default:
      return n * 60 * 60 * 1000;
  }
}

function splitListen(listen: string): { host: string; port: number } {
  const idx = listen.lastIndexOf(":");
  if (idx <= 0) {
    throw new Error(`listen must be host:port, got ${listen}`);
  }

  return { host: listen.slice(0, idx), port: Number(listen.slice(idx + 1)) };
}

async function readJSON(req: IncomingMessage): Promise<unknown> {
  const chunks: Buffer[] = [];
  for await (const chunk of req) {
    chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk));
  }

  const raw = Buffer.concat(chunks).toString("utf8");
  if (!raw) {
    return undefined;
  }

  return JSON.parse(raw);
}

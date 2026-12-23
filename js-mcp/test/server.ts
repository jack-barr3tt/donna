import { spawn, type ChildProcess } from "node:child_process";
import { createServer } from "node:net";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

export type Limits = {
  timeoutMs?: number;
  memoryBytes?: number;
  maxOutputBytes?: number;
};

export type RunningServer = {
  url: string;
  client: Client;
  close: () => Promise<void>;
};

export async function startServer(limits: Limits = {}): Promise<RunningServer> {
  const port = await freePort();
  const listen = `127.0.0.1:${port}`;
  const args = ["--no-node-snapshot", join(root, "dist", "server.js"), "--listen", listen];

  if (limits.timeoutMs !== undefined) {
    args.push("--timeout-ms", String(limits.timeoutMs));
  }

  if (limits.memoryBytes !== undefined) {
    args.push("--memory-bytes", String(limits.memoryBytes));
  }

  if (limits.maxOutputBytes !== undefined) {
    args.push("--max-output-bytes", String(limits.maxOutputBytes));
  }

  const child = spawn(process.execPath, args, {
    cwd: root,
    env: { TZ: "UTC", PATH: process.env.PATH },
    stdio: ["ignore", "pipe", "pipe"],
  });

  try {
    await waitHealthy(child, `http://${listen}/health`);
  } catch (err) {
    child.kill("SIGKILL");
    throw err;
  }

  const url = `http://${listen}/mcp`;
  const client = new Client({ name: "js-mcp-test", version: "0.0.0" });
  await client.connect(new StreamableHTTPClientTransport(new URL(url)));

  return {
    url,
    client,
    close: async () => {
      await client.close();
      await stop(child);
    },
  };
}

export async function callRun(client: Client, script: string): Promise<{ text: string; isError: boolean }> {
  const result = await client.callTool({
    name: "run",
    arguments: { script },
  });
  const text = textContent(result.content);
  return { text, isError: result.isError === true };
}

export function textContent(content: unknown): string {
  if (!Array.isArray(content) || content.length === 0) {
    return "";
  }

  const first = content[0] as { type?: unknown; text?: unknown };
  return first.type === "text" && typeof first.text === "string" ? first.text : "";
}

async function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      if (addr === null || typeof addr === "string") {
        server.close();
        reject(new Error("no free port"));
        return;
      }

      const port = addr.port;
      server.close((err) => {
        if (err) {
          reject(err);
          return;
        }

        resolve(port);
      });
    });
    server.on("error", reject);
  });
}

async function waitHealthy(child: ChildProcess, healthURL: string): Promise<void> {
  const deadline = Date.now() + 10_000;
  let stderr = "";
  child.stderr?.setEncoding("utf8");
  child.stderr?.on("data", (chunk: string) => {
    stderr += chunk;
  });

  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`JavaScript MCP server exited ${child.exitCode}: ${stderr.trim()}`);
    }

    try {
      const res = await fetch(healthURL);
      if (res.ok) {
        return;
      }
    } catch {
      // The server is still starting.
    }

    await sleep(50);
  }

  throw new Error(`JavaScript MCP server did not become healthy: ${stderr.trim()}`);
}

async function stop(child: ChildProcess): Promise<void> {
  if (child.exitCode !== null) {
    return;
  }

  child.kill("SIGTERM");
  await Promise.race([
    new Promise<void>((resolve) => {
      child.once("exit", () => resolve());
    }),
    sleep(2000).then(() => {
      child.kill("SIGKILL");
    }),
  ]);
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, ms);
  });
}

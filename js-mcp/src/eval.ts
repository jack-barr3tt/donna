// Sandboxed evaluator. Each script runs in a fresh isolated-vm isolate
// inside a Node child with the permission model on and an empty environment.
import { readFileSync } from "node:fs";
import ivm from "isolated-vm";

type EvalInput = {
  script?: unknown;
  maxOutputBytes?: unknown;
  memoryBytes?: unknown;
  timeoutMs?: unknown;
};

const input = JSON.parse(readFileSync(0, "utf8")) as EvalInput;
const script = String(input.script ?? "");
const maxOutputBytes = Number(input.maxOutputBytes) || 65536;
const memoryMb = Math.max(8, Math.ceil((Number(input.memoryBytes) || 128 << 20) / (1 << 20)));
const timeoutMs = Number(input.timeoutMs) || 2000;
const logged: string[] = [];

const isolate = new ivm.Isolate({ memoryLimit: memoryMb });
const context = await isolate.createContext();
const jail = context.global;
await jail.set("global", jail.derefInto());
await jail.set(
  "_log",
  new ivm.Reference((...args: unknown[]) => {
    logged.push(args.map((value) => String(value)).join(" "));
  }),
);

try {
  await context.eval(`
    globalThis.console = {
      log: (...args) => _log.applySync(undefined, args.map(String)),
      info: (...args) => _log.applySync(undefined, args.map(String)),
      warn: (...args) => _log.applySync(undefined, args.map(String)),
      error: (...args) => _log.applySync(undefined, args.map(String)),
    };
  `);

  await context.eval(script, { timeout: timeoutMs });
  const value: unknown = await context.eval(
    "Promise.resolve(__donna && Object.prototype.hasOwnProperty.call(__donna, 'default') ? __donna.default : __donna)",
    {
      timeout: timeoutMs,
      promise: true,
      copy: true,
    },
  );
  const text = cut(formatResult(value, logged.join("\n")), maxOutputBytes);
  process.stdout.write(JSON.stringify({ text }));
} catch (err) {
  process.stdout.write(JSON.stringify({ error: limitMessage(err) }));
  process.exitCode = 1;
} finally {
  try {
    isolate.dispose();
  } catch {
    // The isolate may already be gone after a memory-limit abort.
  }
}

function limitMessage(err: unknown): string {
  const message = err instanceof Error ? err.message : String(err);
  if (/timed out/i.test(message)) {
    return "time limit exceeded";
  }

  if (/memory limit|heap out of memory|allocation failed/i.test(message)) {
    return "memory limit exceeded";
  }

  return message;
}

function formatResult(value: unknown, loggedText: string): string {
  if (value === undefined || value === null) {
    return loggedText;
  }

  if (typeof value === "string") {
    return value;
  }

  if (typeof value === "number" || typeof value === "boolean" || typeof value === "bigint") {
    return String(value);
  }

  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
}

function cut(text: string, maxBytes: number): string {
  const buf = Buffer.from(text, "utf8");
  if (buf.length <= maxBytes) {
    return text;
  }

  return buf.subarray(0, maxBytes).toString("utf8") + "\n[output cut]";
}

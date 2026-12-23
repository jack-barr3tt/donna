import assert from "node:assert/strict";
import { after, before, describe, test } from "node:test";
import { callRun, startServer, textContent, type RunningServer } from "./server.ts";

describe("javascript MCP server", () => {
  let server: RunningServer;

  before(async () => {
    server = await startServer();
  });

  after(async () => {
    await server.close();
  });

  test("packages lists the importable packages", async () => {
    const listed = await server.client.listTools();
    const names = listed.tools.map((tool) => tool.name).sort();
    assert.deepEqual(names, ["packages", "run"]);

    const result = await server.client.callTool({ name: "packages", arguments: {} });
    const text = textContent(result.content);
    assert.equal(result.isError === true, false);
    assert.match(text, /"date-fns"/);
    assert.match(text, /"@date-fns\/tz"/);
  });

  test("next Friday is correct across a clock change", async () => {
    const next = await callRun(
      server.client,
      `
        import { nextFriday, format } from "date-fns";
        import { TZDate } from "@date-fns/tz";
        const start = new TZDate("2026-03-27T09:14:00", "Europe/London");
        const next = nextFriday(start);
        return format(next, "yyyy-MM-dd EEEE HH:mm");
      `,
    );
    assert.equal(next.isError, false);
    assert.equal(next.text, "2026-04-03 Friday 09:14");

    const naive = await callRun(
      server.client,
      `
        import { addDays, format } from "date-fns";
        import { TZDate } from "@date-fns/tz";
        const start = new TZDate("2026-03-28T23:30:00", "Europe/London");
        return format(addDays(start, 1), "yyyy-MM-dd");
      `,
    );
    assert.equal(naive.isError, false);
    assert.equal(naive.text, "2026-03-29");
  });

  test("the sandbox cannot reach the host", async () => {
    for (const script of ["return typeof fetch", "return typeof process"]) {
      const got = await callRun(server.client, script);
      assert.equal(got.isError, false, script);
      assert.equal(got.text, "undefined", script);
    }

    for (const script of [
      `return require("fs")`,
      `return fetch("https://example.com")`,
      `return process.env.HOME`,
    ]) {
      const got = await callRun(server.client, script);
      assert.equal(got.isError, true, script);
    }
  });

  test("an unlisted import is rejected", async () => {
    const got = await callRun(server.client, 'import { parse } from "yaml";\nreturn parse("a: 1")');
    assert.equal(got.isError, true);
    assert.match(got.text, /yaml/);
  });

  test("a script error is returned as a tool error", async () => {
    const got = await callRun(server.client, `throw new Error("bad date")`);
    assert.equal(got.isError, true);
    assert.match(got.text, /bad date/);
  });
});

describe("javascript MCP limits", () => {
  test("an endless loop and a memory hog are stopped", async () => {
    const server = await startServer({
      timeoutMs: 300,
      memoryBytes: 64 << 20,
      maxOutputBytes: 1024,
    });

    try {
      const loopStarted = Date.now();
      const loop = await callRun(server.client, "while (true) {}");
      assert.equal(loop.isError, true);
      assert.match(loop.text, /time limit/);
      assert.ok(Date.now() - loopStarted < 3000);

      const memoryStarted = Date.now();
      const memory = await callRun(
        server.client,
        `
          const chunks = [];
          while (true) {
            chunks.push("x".repeat(100000));
          }
        `,
      );
      assert.equal(memory.isError, true);
      assert.ok(Date.now() - memoryStarted < 3000);
    } finally {
      await server.close();
    }
  });
});

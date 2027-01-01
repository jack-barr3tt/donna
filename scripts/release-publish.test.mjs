import assert from "node:assert/strict";
import { test } from "node:test";
import { artifactsForDiff } from "./release-publish.mjs";

test("api changes publish the image", () => {
  assert.deepEqual(artifactsForDiff(["api/main.go", "DEV.md"]), ["image"]);
});

test("docs-only changes skip the image", () => {
  assert.deepEqual(artifactsForDiff(["DEV.md", "RELEASING.md"]), []);
});

test("js-mcp server changes publish the image", () => {
  assert.deepEqual(artifactsForDiff(["js-mcp/src/server.ts"]), ["image"]);
});

test("mcp-runner changes publish the image", () => {
  assert.deepEqual(artifactsForDiff(["mcp-runner/main.go"]), ["image"]);
});

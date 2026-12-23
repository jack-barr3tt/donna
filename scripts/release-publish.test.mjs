import assert from "node:assert/strict";
import { test } from "node:test";
import { artifactsForDiff } from "./release-publish.mjs";

test("backend changes publish the image", () => {
  assert.deepEqual(artifactsForDiff(["backend/main.go", "docs/spec.md"]), ["image"]);
});

test("docs-only changes skip the image", () => {
  assert.deepEqual(artifactsForDiff(["docs/spec.md", "RELEASING.md"]), []);
});

test("js-mcp server changes publish the image", () => {
  assert.deepEqual(artifactsForDiff(["js-mcp/src/server.ts"]), ["image"]);
});

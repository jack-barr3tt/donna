import assert from "node:assert/strict";
import { test } from "node:test";
import { resolveLabels } from "./check-label.mjs";

test("pipeline labels are split from the Woodpecker environment", () => {
  assert.deepEqual(resolveLabels({ CI_COMMIT_PULL_REQUEST_LABELS: "docs, ci" }), ["docs", "ci"]);
});

test("missing pipeline labels are empty", () => {
  assert.deepEqual(resolveLabels({}), []);
});

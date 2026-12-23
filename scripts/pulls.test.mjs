import assert from "node:assert/strict";
import { test } from "node:test";
import { listedPull, mergedPullInRange } from "./pulls.mjs";

test("a merged pull request is kept when its merge commit is in range", () => {
  const shas = new Set(["abc123"]);
  assert.equal(
    mergedPullInRange({ merged_at: "2026-12-01T00:00:00Z", merge_commit_sha: "abc123" }, shas),
    true,
  );
  assert.equal(
    mergedPullInRange({ merged_at: "2026-12-01T00:00:00Z", merge_commit_sha: "def456" }, shas),
    false,
  );
  assert.equal(mergedPullInRange({ merged_at: null, merge_commit_sha: "abc123" }, shas), false);
});

test("listed pull requests keep the number, title, url and label names", () => {
  assert.deepEqual(
    listedPull({
      number: 4,
      title: "Add capture inbox",
      html_url: "https://github.com/example/donna/pull/4",
      labels: [{ name: "feature" }, { name: "ci" }],
      merged_at: "2026-12-01T00:00:00Z",
    }),
    {
      number: 4,
      title: "Add capture inbox",
      url: "https://github.com/example/donna/pull/4",
      labels: ["feature", "ci"],
      mergedAt: "2026-12-01T00:00:00Z",
    },
  );
});

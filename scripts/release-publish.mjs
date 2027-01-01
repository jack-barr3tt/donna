import { realpathSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { git, previousVersionTag } from "./pulls.mjs";

export const releaseArtifacts = ["image"];

const watches = {
  image: (path) =>
    path.startsWith("api/") ||
    path.startsWith("agent/") ||
    path.startsWith("memory/") ||
    path.startsWith("shared/") ||
    path.startsWith("database/") ||
    path.startsWith("deploy/") ||
    path.startsWith("web/") ||
    path.startsWith("js-mcp/") ||
    path.startsWith("mcp-runner/") ||
    path === "config.example.yaml" ||
    path === "go.mod" ||
    path === "go.sum" ||
    path === "generate.go",
};

export function artifactsForDiff(paths) {
  return releaseArtifacts.filter((name) => paths.some((path) => watches[name](path)));
}

function changedPaths(from) {
  return git(["diff", "--name-only", from, "HEAD"])
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
}

function main() {
  const from = previousVersionTag(process.env.CI_COMMIT_TAG || "");
  const names = from ? artifactsForDiff(changedPaths(from)) : releaseArtifacts;
  process.stdout.write(names.join("\n") + (names.length ? "\n" : ""));
}

if (process.argv[1] && realpathSync(process.argv[1]) === realpathSync(fileURLToPath(import.meta.url))) {
  try {
    main();
  } catch (error) {
    console.error(error.message);
    process.exit(1);
  }
}

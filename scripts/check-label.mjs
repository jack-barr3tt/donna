import { pathToFileURL } from "node:url";
import { changeTypeNames, selectChangeType, splitLabels } from "./notes.mjs";

export function resolveLabels(env) {
  return splitLabels(env.CI_COMMIT_PULL_REQUEST_LABELS || "");
}

async function main() {
  const labels = resolveLabels(process.env);
  const { type, found } = selectChangeType(labels);
  if (type) {
    console.log(type);
    return;
  }
  if (found.length > 1) console.error(`pull request has ${found.join(" and ")}`);
  else console.error("pull request has no change type");
  console.error(`add one of: ${changeTypeNames.join(", ")}`);
  process.exitCode = 1;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  await main();
}

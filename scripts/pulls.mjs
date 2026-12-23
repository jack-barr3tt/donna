import { spawnSync } from "node:child_process";
import { Octokit } from "octokit";

export function git(args) {
  const result = spawnSync("git", args, { encoding: "utf8" });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    throw new Error((result.stderr || `git ${args.join(" ")}`).trim());
  }
  return result.stdout;
}

export function commitShas(from, to = "HEAD") {
  const args = ["log", "--reverse", "--format=%H"];
  args.push(from ? `${from}..${to}` : to);
  return git(args)
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
}

export function headDate(rev = "HEAD") {
  return git(["log", "-1", "--format=%cs", rev]).trim();
}

export function previousVersionTag(current = "") {
  const tags = git(["tag", "-l", "v*", "--sort=-v:refname"])
    .split("\n")
    .map((line) => line.trim())
    .filter((tag) => /^v\d+\.\d+\.\d+$/.test(tag) && tag !== current);
  for (const candidate of tags) {
    const ancestor = spawnSync("git", ["merge-base", "--is-ancestor", candidate, current || "HEAD"]);
    if (ancestor.status === 0) return candidate;
  }
  return "";
}

export function repository() {
  if (process.env.CI_REPO_OWNER && process.env.CI_REPO_NAME) {
    return `${process.env.CI_REPO_OWNER}/${process.env.CI_REPO_NAME}`;
  }
  if (process.env.CI_REPO && process.env.CI_REPO.includes("/")) return process.env.CI_REPO;
  const remote = git(["remote", "get-url", "origin"]).trim();
  const match = /github\.com[:/]([^/]+)\/(.+?)(?:\.git)?$/.exec(remote);
  if (!match) throw new Error("could not read the GitHub repository from origin");
  return `${match[1]}/${match[2]}`;
}

export function repoParts(repo = repository()) {
  const slash = repo.indexOf("/");
  if (slash <= 0 || slash === repo.length - 1) {
    throw new Error(`invalid GitHub repository ${repo}`);
  }
  return { owner: repo.slice(0, slash), repo: repo.slice(slash + 1) };
}

export function githubToken() {
  if (process.env.GITHUB_TOKEN) return process.env.GITHUB_TOKEN;
  if (process.env.GH_TOKEN) return process.env.GH_TOKEN;
  const result = spawnSync("gh", ["auth", "token"], { encoding: "utf8" });
  if (result.status === 0) return result.stdout.trim();
  return "";
}

export function mergedPullInRange(pull, shas) {
  return Boolean(pull?.merged_at && pull.merge_commit_sha && shas.has(pull.merge_commit_sha));
}

export function listedPull(pull) {
  return {
    number: pull.number,
    title: pull.title || "",
    url: pull.html_url,
    labels: (pull.labels || []).map((label) => label.name),
    mergedAt: pull.merged_at || "",
  };
}

export function octokit(token = githubToken()) {
  return new Octokit({
    auth: token || undefined,
    userAgent: "donna-release",
  });
}

export async function getPull(number, token = githubToken()) {
  const { owner, repo } = repoParts();
  const { data } = await octokit(token).rest.pulls.get({
    owner,
    repo,
    pull_number: Number(number),
  });
  return data;
}

export async function pullsBetween(repo, from, to, token) {
  const client = octokit(token);
  const { owner, repo: name } = repoParts(repo);
  const shas = new Set(commitShas(from, to));
  const fromTime = from ? Date.parse(git(["log", "-1", "--format=%cI", from]).trim()) : 0;
  const seen = new Map();
  try {
    for await (const { data } of client.paginate.iterator(client.rest.pulls.list, {
      owner,
      repo: name,
      state: "closed",
      sort: "updated",
      direction: "desc",
      per_page: 100,
    })) {
      for (const pull of data) {
        if (!mergedPullInRange(pull, shas) || seen.has(pull.number)) continue;
        seen.set(pull.number, listedPull(pull));
      }
      if (fromTime && data.length > 0 && Date.parse(data[data.length - 1].updated_at) < fromTime) {
        break;
      }
    }
  } catch (error) {
    if (error.status === 403 || error.status === 429) {
      throw new Error(
        `${error.message}. Set GITHUB_TOKEN or GH_TOKEN, or run gh auth login.`,
      );
    }
    throw error;
  }
  return [...seen.values()]
    .sort((a, b) => a.mergedAt.localeCompare(b.mergedAt) || a.number - b.number)
    .map(({ mergedAt, ...pull }) => pull);
}

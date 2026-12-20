import { changeTypeNames, releaseNotes } from "./notes.mjs";
import { githubToken, headDate, octokit, previousVersionTag, pullsBetween, repoParts, repository } from "./pulls.mjs";

const token = githubToken();
const tag = process.env.CI_COMMIT_TAG || "";
if (!token) {
  console.error("GITHUB_TOKEN is empty");
  process.exit(1);
}
if (!/^v\d+\.\d+\.\d+$/.test(tag)) {
  console.error("CI_COMMIT_TAG is not a version tag");
  process.exit(1);
}

const fullRepo = repository();
const { owner, repo } = repoParts(fullRepo);
const version = tag.slice(1);
const from = previousVersionTag(tag);
const pulls = await pullsBetween(fullRepo, from, tag, token);
const { notes, errors } = releaseNotes(pulls, version, headDate(tag));
if (errors.length > 0) {
  for (const error of errors) console.error(error);
  console.error(`add one of: ${changeTypeNames.join(", ")}`);
  process.exit(1);
}
if (!notes) {
  console.error(`no merged pull requests since ${from || "the start"}`);
  process.exit(1);
}
process.stdout.write(notes);

const client = octokit(token);
try {
  const created = await client.rest.repos.createRelease({
    owner,
    repo,
    tag_name: tag,
    name: version,
    body: notes,
  });
  console.log(created.data.html_url);
} catch (error) {
  if (error.status !== 422) {
    console.error(error.message);
    process.exit(1);
  }
  const existing = await client.rest.repos.getReleaseByTag({ owner, repo, tag });
  const updated = await client.rest.repos.updateRelease({
    owner,
    repo,
    release_id: existing.data.id,
    name: version,
    body: notes,
  });
  console.log(updated.data.html_url);
}

#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { latestVersion, listMigrations, newMigrationsNotAfterBase } from "./lib/migrations.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

function git(args) {
  return execFileSync("git", args, { cwd: root, encoding: "utf8" }).trim();
}

function resolveBase() {
  if (process.env.MIGRATION_BASE) return process.env.MIGRATION_BASE;
  const event = process.env.CI_PIPELINE_EVENT || "";
  if (event === "pull_request" || event === "pull_request_metadata") {
    const target = process.env.CI_COMMIT_TARGET_BRANCH || "main";
    try {
      git(["fetch", "origin", target]);
    } catch {
      // The clone may already contain the target branch.
    }
    return git(["merge-base", "HEAD", "origin/" + target]);
  }
  if (event === "tag") {
    const tag = process.env.CI_COMMIT_TAG;
    try {
      git(["fetch", "--tags"]);
    } catch {
      // Tags may already be present.
    }
    try {
      return git(["describe", "--tags", "--abbrev=0", tag + "^"]);
    } catch {
      return git(["rev-list", "--max-parents=0", "HEAD"]);
    }
  }
  const prev = process.env.CI_PREV_COMMIT_SHA;
  if (prev && !/^0+$/.test(prev)) return prev;
  try {
    return git(["rev-parse", "HEAD~1"]);
  } catch {
    return git(["rev-list", "--max-parents=0", "HEAD"]);
  }
}

function extractMigrations(rev, dest) {
  fs.mkdirSync(dest, { recursive: true });
  let listed = "";
  try {
    listed = git(["ls-tree", "-r", "--name-only", rev, "database/migrations"]);
  } catch {
    return;
  }
  if (!listed) return;
  for (const file of listed.split("\n")) {
    if (!file.endsWith(".sql")) continue;
    const body = execFileSync("git", ["show", rev + ":" + file], { cwd: root });
    fs.writeFileSync(path.join(dest, path.basename(file)), body);
  }
}

function databaseURL() {
  return process.env.TEST_DATABASE_URL || process.env.DATABASE_URL || "";
}

function withDatabase(raw, name) {
  const url = new URL(raw);
  url.pathname = "/" + name;
  return url.toString();
}

function psql(url, sql) {
  execFileSync("psql", [url, "-v", "ON_ERROR_STOP=1", "-c", sql], { stdio: "inherit" });
}

function runGoose(dir, url) {
  execFileSync("go", ["tool", "goose", "-dir", dir, "postgres", url, "up"], {
    cwd: path.join(root, "backend"),
    stdio: "inherit",
  });
}

function applyCheck(baseDir, headDir, adminURL) {
  const name = "mig_" + Date.now().toString(16);
  psql(adminURL, "CREATE DATABASE " + name);
  try {
    const url = withDatabase(adminURL, name);
    if (listMigrations(baseDir).length > 0) runGoose(baseDir, url);
    runGoose(headDir, url);
  } finally {
    psql(adminURL, "DROP DATABASE IF EXISTS " + name + " WITH (FORCE)");
  }
}

function main() {
  const base = resolveBase();
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "donna-base-mig-"));
  try {
    extractMigrations(base, tmp);
    const baseMigrations = listMigrations(tmp);
    const headDir = path.join(root, "database", "migrations");
    const headMigrations = listMigrations(headDir);
    const bad = newMigrationsNotAfterBase(baseMigrations, headMigrations);
    if (bad.length > 0) {
      console.error(
        "new migrations must have a version greater than the base's latest (" +
          latestVersion(baseMigrations) +
          "): " +
          bad.map((migration) => migration.name).join(", "),
      );
      process.exit(1);
    }

    const adminURL = databaseURL();
    if (!adminURL) {
      console.log("migration versions are ordered; skip apply check because TEST_DATABASE_URL is unset");
      return;
    }
    applyCheck(tmp, headDir, adminURL);
    console.log("migrations apply from base " + base + " to head");
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

main();

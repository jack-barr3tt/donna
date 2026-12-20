import fs from "node:fs";
import path from "node:path";

const FILE_RE = /^(\d+)_.*\.sql$/;

export function migrationVersion(filename) {
  const match = FILE_RE.exec(path.basename(filename));
  if (!match) return null;
  return Number(match[1]);
}

export function listMigrations(dir) {
  if (!fs.existsSync(dir)) return [];
  return fs
    .readdirSync(dir)
    .filter((name) => FILE_RE.test(name))
    .map((name) => ({ name, version: migrationVersion(name) }))
    .sort((a, b) => a.version - b.version || a.name.localeCompare(b.name));
}

export function latestVersion(migrations) {
  if (migrations.length === 0) return 0;
  return migrations[migrations.length - 1].version;
}

export function newMigrationsNotAfterBase(baseMigrations, headMigrations) {
  const baseNames = new Set(baseMigrations.map((migration) => migration.name));
  const baseLatest = latestVersion(baseMigrations);
  return headMigrations.filter(
    (migration) => !baseNames.has(migration.name) && migration.version <= baseLatest,
  );
}

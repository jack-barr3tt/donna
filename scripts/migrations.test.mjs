import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { migrationVersion, newMigrationsNotAfterBase } from "./lib/migrations.mjs";

describe("migrationVersion", () => {
  it("reads the numeric prefix", () => {
    assert.equal(migrationVersion("00004_attachments_sync.sql"), 4);
  });
});

describe("newMigrationsNotAfterBase", () => {
  const base = [
    { name: "00001_initial.sql", version: 1 },
    { name: "00004_attachments_sync.sql", version: 4 },
  ];

  it("allows a new migration after the base latest", () => {
    const bad = newMigrationsNotAfterBase(base, [...base, { name: "00005_more.sql", version: 5 }]);
    assert.deepEqual(bad, []);
  });

  it("rejects a new migration dated before the base latest", () => {
    const bad = newMigrationsNotAfterBase(base, [...base, { name: "00003_too_old.sql", version: 3 }]);
    assert.equal(bad.length, 1);
    assert.equal(bad[0].name, "00003_too_old.sql");
  });
});

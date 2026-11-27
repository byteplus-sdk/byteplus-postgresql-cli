import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import test from "node:test";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const packageJSON = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
const assemble = fs.readFileSync(path.join(root, "scripts", "release-assemble.mjs"), "utf8");
const publish = fs.readFileSync(path.join(root, "scripts", "release-publish.mjs"), "utf8");

test("release script builds all six platform packages", () => {
  for (const target of Object.keys(packageJSON.optionalDependencies)) {
    assert.match(target, /^@byteplus-postgresql\/cli-(darwin|linux|win32)-(x64|arm64)$/);
  }
  assert.equal(Object.keys(packageJSON.optionalDependencies).length, 6);
  assert.match(assemble, /CGO_ENABLED:\s*"0"/);
  assert.match(assemble, /optionalDependencies/);
});

test("assembly works without release branch or tag gates", () => {
  assert.match(assemble, /assembly requires a clean working tree/);
  assert.doesNotMatch(assemble, /publish requires branch/);
  assert.match(assemble, /npm.*pack.*dry-run/);
});

test("publishing enforces release branch and tag gates", () => {
  assert.match(publish, /const releaseBranch = "master";/);
  assert.doesNotMatch(publish, /process\.env\.RELEASE_BRANCH/);
  assert.match(publish, /publish requires branch/);
  assert.match(publish, /publish requires a clean working tree/);
  assert.match(publish, /publish requires exactly one vX\.Y\.Z tag at HEAD/);
  assert.match(publish, /registry\.npmjs\.org/);
});

test("publishing rejects a non-master branch even with an environment override", () => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), "byteplus-pg-release-branch-"));
  try {
    fs.mkdirSync(path.join(temp, "scripts"));
    fs.copyFileSync(path.join(root, "scripts/release-publish.mjs"), path.join(temp, "scripts/release-publish.mjs"));
    const init = spawnSync("git", ["init", "-b", "feature-release"], { cwd: temp, encoding: "utf8" });
    assert.equal(init.status, 0, init.stderr);
    const commit = spawnSync("git", ["-c", "user.name=Release Test", "-c", "user.email=release@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "test fixture"], { cwd: temp, encoding: "utf8" });
    assert.equal(commit.status, 0, commit.stderr);
    const result = spawnSync(process.execPath, ["scripts/release-publish.mjs"], {
      cwd: temp,
      env: { ...process.env, RELEASE_BRANCH: "feature-release" },
      encoding: "utf8",
    });
    const output = `${result.stdout}\n${result.stderr}`;
    assert.notEqual(result.status, 0);
    assert.match(output, /publish requires branch master; current branch is feature-release/);
    assert.doesNotMatch(output, /Published|Assembled/);
  } finally {
    fs.rmSync(temp, { recursive: true, force: true });
  }
});

test("release package contains the launcher and provider Skill", () => {
  for (const file of ["bin/cli.js", "bin/install.js", "bin/paths.js"]) {
    assert.ok(fs.existsSync(path.join(root, file)), `${file} is missing`);
  }
  assert.ok(fs.existsSync(path.join(root, "skills", "byteplus-postgresql", "SKILL.md")));
});

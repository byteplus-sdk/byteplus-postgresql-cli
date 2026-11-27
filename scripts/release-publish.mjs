#!/usr/bin/env node

"use strict";

import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const packageName = "@byteplus-postgresql/cli";
const registry = process.env.NPM_REGISTRY || "https://registry.npmjs.org/";
const releaseBranch = "master";
const capture = (command, args) => execFileSync(command, args, { cwd: root, encoding: "utf8" }).trim();
const run = (command, args, options = {}) => execFileSync(command, args, { cwd: root, stdio: "inherit", ...options });
const fail = (message) => {
  console.error(`\n${message}\n`);
  process.exit(1);
};

const branch = capture("git", ["rev-parse", "--abbrev-ref", "HEAD"]);
if (branch !== releaseBranch) fail(`publish requires branch ${releaseBranch}; current branch is ${branch}`);
if (capture("git", ["status", "--porcelain"])) fail("publish requires a clean working tree");
const tags = capture("git", ["tag", "--points-at", "HEAD"])
  .split("\n")
  .filter((tag) => /^v\d+\.\d+\.\d+$/.test(tag));
if (tags.length !== 1) fail("publish requires exactly one vX.Y.Z tag at HEAD");

const version = tags[0].slice(1);
run(process.execPath, [path.join(root, "scripts", "release-assemble.mjs")], {
  env: { ...process.env, RELEASE_VERSION: version },
});

const stage = path.join(root, "dist", "npm");
const packageDirs = fs.readdirSync(stage, { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => path.join(stage, entry.name));
for (const directory of packageDirs) {
  run("npm", ["publish", "--registry", registry], { cwd: directory });
}
console.log(`Published ${packageName}@${version}`);

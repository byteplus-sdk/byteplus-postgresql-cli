#!/usr/bin/env node

"use strict";

import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const packageName = "@byteplus-postgresql/cli";
const binary = "byteplus-postgresql-cli";
const targets = [
  { goos: "darwin", goarch: "amd64", os: "darwin", cpu: "x64", ext: "" },
  { goos: "darwin", goarch: "arm64", os: "darwin", cpu: "arm64", ext: "" },
  { goos: "linux", goarch: "amd64", os: "linux", cpu: "x64", ext: "" },
  { goos: "linux", goarch: "arm64", os: "linux", cpu: "arm64", ext: "" },
  { goos: "windows", goarch: "amd64", os: "win32", cpu: "x64", ext: ".exe" },
  { goos: "windows", goarch: "arm64", os: "win32", cpu: "arm64", ext: ".exe" },
];

const capture = (command, args) =>
  execFileSync(command, args, { cwd: root, encoding: "utf8" }).trim();
const run = (command, args, options = {}) =>
  execFileSync(command, args, { cwd: root, stdio: "inherit", ...options });
const fail = (message) => {
  console.error(`\n${message}\n`);
  process.exit(1);
};

if (capture("git", ["status", "--porcelain"])) fail("assembly requires a clean working tree");

const tags = capture("git", ["tag", "--points-at", "HEAD"])
  .split("\n")
  .filter((tag) => /^v\d+\.\d+\.\d+$/.test(tag));
const version = process.env.RELEASE_VERSION || (tags.length === 1 ? tags[0].slice(1) : "0.0.0");
const gitHead = capture("git", ["rev-parse", "HEAD"]);
const modulePath = fs.readFileSync(path.join(root, "go.mod"), "utf8").match(/^module\s+(\S+)$/m)?.[1];
if (!modulePath) fail("go.mod has no module declaration");

const stage = path.join(root, "dist", "npm");
fs.rmSync(stage, { recursive: true, force: true });
fs.mkdirSync(stage, { recursive: true });
const platformPackage = (target) => `${packageName}-${target.os}-${target.cpu}`;
const common = {
  version,
  gitHead,
  description: "BytePlus PostgreSQL CLI native binary",
  license: "MIT",
  homepage: "https://github.com/byteplus-sdk/byteplus-postgresql-cli",
  repository: { type: "git", url: "git+https://github.com/byteplus-sdk/byteplus-postgresql-cli.git" },
};
const ldflags = `-s -w -X ${modulePath}/cmd.Version=${version}`;
const platformDirs = [];

for (const target of targets) {
  const name = platformPackage(target);
  const directory = path.join(stage, `cli-${target.os}-${target.cpu}`);
  fs.mkdirSync(path.join(directory, "bin"), { recursive: true });
  const output = path.join(directory, "bin", `${binary}${target.ext}`);
  run("go", ["build", "-trimpath", "-ldflags", ldflags, "-o", output, "."], {
    env: {
      ...process.env,
      CGO_ENABLED: "0",
      GOWORK: "off",
      GOOS: target.goos,
      GOARCH: target.goarch,
    },
  });
  fs.chmodSync(output, 0o755);
  fs.writeFileSync(
    path.join(directory, "package.json"),
    `${JSON.stringify({ name, ...common, os: [target.os], cpu: [target.cpu], files: ["bin/"] }, null, 2)}\n`
  );
  platformDirs.push(directory);
}

const rootPackage = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
const mainDir = path.join(stage, "cli");
fs.mkdirSync(path.join(mainDir, "bin"), { recursive: true });
for (const file of ["cli.js", "install.js", "paths.js"]) {
  fs.copyFileSync(path.join(root, "bin", file), path.join(mainDir, "bin", file));
}
fs.cpSync(path.join(root, "skills"), path.join(mainDir, "skills"), { recursive: true });
fs.writeFileSync(
  path.join(mainDir, "package.json"),
  `${JSON.stringify({
    ...rootPackage,
    version,
    gitHead,
    optionalDependencies: Object.fromEntries(targets.map((target) => [platformPackage(target), version])),
  }, null, 2)}\n`
);

for (const directory of platformDirs) run("npm", ["pack", "--dry-run"], { cwd: directory });
run("npm", ["pack", "--dry-run"], { cwd: mainDir });
console.log(`Assembled ${packageName}@${version} in ${stage}`);

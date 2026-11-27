#!/usr/bin/env node

"use strict";

import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { DATA_ROOT } from "./paths.js";

const packageName = "@byteplus-postgresql/cli";
const packageSpec = `${packageName}@latest`;
const binaryName = "byteplus-postgresql-cli";
const skillName = "byteplus-postgresql";
const registry = process.env.NPM_REGISTRY || "https://registry.npmjs.org";
const isWindows = process.platform === "win32";
const packageRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const skillSource = path.join(packageRoot, "skills", skillName);

function skillInstallRoot() {
  const traeHome = process.env.TRAE_HOME?.trim();
  return traeHome ? path.join(traeHome, "skills") : path.join(os.homedir(), ".agents", "skills");
}

function installedSkillPath() {
  return path.join(skillInstallRoot(), skillName);
}

function syncSkill() {
  if (!fs.existsSync(path.join(skillSource, "SKILL.md"))) {
    throw new Error(`Skill source not found at ${skillSource}`);
  }
  const target = installedSkillPath();
  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.rmSync(target, { recursive: true, force: true });
  fs.cpSync(skillSource, target, { recursive: true });
  return target;
}

function npm(args) {
  const result = spawnSync(isWindows ? "npm.cmd" : "npm", args, {
    cwd: os.tmpdir(),
    stdio: "inherit",
  });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`npm exited with status ${result.status ?? 1}`);
}

function uninstall() {
  if (!process.argv.slice(2).includes("--yes")) {
    console.error(`Refusing to uninstall without --yes. Run: ${binaryName} uninstall --yes`);
    process.exit(2);
  }
  fs.rmSync(installedSkillPath(), { recursive: true, force: true });
  npm(["uninstall", "-g", packageName, `--registry=${registry}`]);
  fs.rmSync(DATA_ROOT, { recursive: true, force: true });
  console.error("Uninstall complete.");
}

function install() {
  const args = ["install", "-g", packageSpec, `--registry=${registry}`];
  if (process.argv.slice(2).includes("--force")) args.push("--force");
  npm(args);
  const skillPath = syncSkill();
  console.error(`Skill installed to ${skillPath}`);
  console.error(`Setup complete. Run: ${binaryName} --version`);
}

if (process.argv[2] === "uninstall") {
  uninstall();
} else {
  install();
}

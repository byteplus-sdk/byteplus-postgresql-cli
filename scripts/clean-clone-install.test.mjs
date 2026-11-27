import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const registry = "https://registry.npmjs.org";
const packageName = "@byteplus-postgresql/cli";

function run(command, args, cwd, env = {}) {
  return execFileSync(command, args, {
    cwd,
    env: { ...process.env, ...env },
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
}

function findInstalledPackage(rootDir, packageName) {
  const segments = packageName.split("/");
  const candidate = path.join(rootDir, "node_modules", ...segments);
  if (fs.existsSync(path.join(candidate, "package.json"))) return candidate;
  const nodeModulesRoot = run("npm", ["root", "--prefix", rootDir], rootDir).trim();
  const fallback = path.join(nodeModulesRoot, ...segments);
  if (fs.existsSync(path.join(fallback, "package.json"))) return fallback;
  throw new Error(`installed package not found at ${candidate} or ${fallback}`);
}

test("clean clone installs the public npm package layout", { timeout: 180_000 }, () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "byteplus-postgresql-cli-clean-clone-"));
  const cloneRoot = path.join(tempRoot, "clone");
  const packageRoot = path.join(tempRoot, "package");
  const installRoot = path.join(tempRoot, "install");
  const npmCache = path.join(tempRoot, "npm-cache");
  fs.mkdirSync(cloneRoot);
  fs.mkdirSync(packageRoot);
  fs.mkdirSync(installRoot);

  try {
    const archive = run("git", ["archive", "HEAD"], root);
    execFileSync("tar", ["-x", "-C", cloneRoot], { input: archive, stdio: ["pipe", "ignore", "pipe"] });

    const tarball = run("npm", ["pack", "--pack-destination", packageRoot], cloneRoot, {
      NPM_CONFIG_CACHE: npmCache,
    }).trim().split("\n").at(-1);
    const tarballPath = path.join(packageRoot, tarball);
    assert.ok(fs.existsSync(tarballPath), `missing package tarball ${tarballPath}`);

    run("npm", ["install", "--ignore-scripts", "--omit=optional", "--registry", registry, "--prefix", installRoot, tarballPath], root, {
      NPM_CONFIG_CACHE: npmCache,
    });
    const installedRoot = findInstalledPackage(installRoot, packageName);
    const installedPackage = JSON.parse(fs.readFileSync(path.join(installedRoot, "package.json"), "utf8"));
    assert.equal(installedPackage.name, packageName);
    assert.equal(installedPackage.license, "MIT");
    assert.ok(fs.existsSync(path.join(installedRoot, "skills", "byteplus-postgresql", "SKILL.md")));
  } finally {
    fs.rmSync(tempRoot, { recursive: true, force: true });
  }
});

test("real public registry installation is opt-in", { skip: !process.env.CLEAN_CLONE_REAL_REGISTRY }, () => {
  const version = process.env.CLEAN_CLONE_VERSION || "latest";
  const prefix = fs.mkdtempSync(path.join(os.tmpdir(), "byteplus-postgresql-cli-public-install-"));
  try {
    run("npm", ["install", "--ignore-scripts", "--registry", registry, "--prefix", prefix, `${packageName}@${version}`], root);
    const installed = findInstalledPackage(prefix, packageName);
    assert.equal(JSON.parse(fs.readFileSync(path.join(installed, "package.json"), "utf8")).name, packageName);
  } finally {
    fs.rmSync(prefix, { recursive: true, force: true });
  }
});

import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const packageName = "@byteplus-postgresql/cli";
const targets = [
  { os: "darwin", cpu: "x64", binary: "byteplus-postgresql-cli" },
  { os: "darwin", cpu: "arm64", binary: "byteplus-postgresql-cli" },
  { os: "linux", cpu: "x64", binary: "byteplus-postgresql-cli" },
  { os: "linux", cpu: "arm64", binary: "byteplus-postgresql-cli" },
  { os: "win32", cpu: "x64", binary: "byteplus-postgresql-cli.exe" },
  { os: "win32", cpu: "arm64", binary: "byteplus-postgresql-cli.exe" },
];

function run(command, args, cwd, env = {}) {
  return execFileSync(command, args, {
    cwd,
    env: { ...process.env, ...env },
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
}

function currentTarget() {
  const platform = process.platform;
  const cpu = process.arch === "x64" ? "x64" : process.arch === "arm64" ? "arm64" : process.arch;
  return { os: platform, cpu, binary: platform === "win32" ? "byteplus-postgresql-cli.exe" : "byteplus-postgresql-cli" };
}

test("launcher package metadata covers every release target", () => {
  const packageJSON = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
  const dependencies = Object.keys(packageJSON.optionalDependencies).sort();
  assert.deepEqual(
    dependencies,
    targets.map((target) => `${packageName}-${target.os}-${target.cpu}`).sort()
  );
});

test("assembled platform packages contain the expected native binaries", { skip: !fs.existsSync(path.join(root, "dist", "npm")) }, () => {
  for (const target of targets) {
    const directory = path.join(root, "dist", "npm", `cli-${target.os}-${target.cpu}`);
    if (!fs.existsSync(directory)) continue;
    const packageJSON = JSON.parse(fs.readFileSync(path.join(directory, "package.json"), "utf8"));
    assert.deepEqual(packageJSON.os, [target.os]);
    assert.deepEqual(packageJSON.cpu, [target.cpu]);
    assert.ok(fs.existsSync(path.join(directory, "bin", target.binary)));
  }
});

test("launcher runs version and help on the current host", { timeout: 30_000 }, () => {
  const target = currentTarget();
  const nativePackage = `${packageName}-${target.os}-${target.cpu}`;
  const packageJSON = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
  assert.ok(packageJSON.optionalDependencies[nativePackage], `unsupported host target ${target.os}-${target.cpu}`);
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "byteplus-postgresql-cli-launcher-"));
  try {
    const packageRoot = path.join(tempRoot, "package");
    const platformRoot = path.join(packageRoot, "node_modules", "@byteplus-postgresql", `cli-${target.os}-${target.cpu}`);
    fs.mkdirSync(path.join(packageRoot, "bin"), { recursive: true });
    fs.mkdirSync(path.join(platformRoot, "bin"), { recursive: true });
    for (const file of ["cli.js", "paths.js"]) {
      fs.copyFileSync(path.join(root, "bin", file), path.join(packageRoot, "bin", file));
    }
    fs.writeFileSync(path.join(packageRoot, "package.json"), JSON.stringify({
      name: packageName,
      version: "0.0.0-test",
      type: "module",
    }));
    fs.writeFileSync(path.join(platformRoot, "package.json"), JSON.stringify({
      name: nativePackage,
      version: "0.0.0-test",
    }));
    run("go", ["build", "-trimpath", "-o", path.join(platformRoot, "bin", target.binary), "."], root, {
      GOWORK: "off",
      CGO_ENABLED: "0",
    });
    const version = run("node", [path.join(packageRoot, "bin", "cli.js"), "--version"], packageRoot).trim();
    assert.match(version, /^\S+$/);
    const help = run("node", [path.join(packageRoot, "bin", "cli.js"), "--help"], packageRoot);
    assert.match(help, /BytePlus PostgreSQL CLI/);
    assert.match(help, /byteplus-postgresql-cli/);
  } finally {
    fs.rmSync(tempRoot, { recursive: true, force: true });
  }
});

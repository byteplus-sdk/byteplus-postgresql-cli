import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

test("npm package exposes the BytePlus PostgreSQL launcher name", () => {
  const packageJSON = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
  assert.equal(packageJSON.name, "@byteplus-postgresql/cli");
  assert.deepEqual(packageJSON.bin, { "byteplus-postgresql-cli": "bin/cli.js" });
  for (const dependency of Object.keys(packageJSON.optionalDependencies)) {
    assert.match(dependency, /^@byteplus-postgresql\/cli-/);
  }
});

test("launcher and installer use the new binary and data root", () => {
  const launcher = fs.readFileSync(path.join(root, "bin", "cli.js"), "utf8");
  const installer = fs.readFileSync(path.join(root, "bin", "install.js"), "utf8");
  const paths = fs.readFileSync(path.join(root, "bin", "paths.js"), "utf8");
  const combined = `${launcher}\n${installer}\n${paths}`;

  assert.match(combined, /@byteplus-postgresql\/cli/);
  assert.match(combined, /byteplus-postgresql-cli/);
  assert.match(combined, /\.byteplus-postgresql/);
  assert.doesNotMatch(combined, /bytedance-postgresql-cli/i);
  assert.doesNotMatch(combined, /bytecloud/i);
});

test("installer syncs the bundled Skill to the Trae/Codex skill directory", () => {
  const installer = fs.readFileSync(path.join(root, "bin", "install.js"), "utf8");
  assert.match(installer, /TRAE_HOME/);
  assert.match(installer, /"\.agents", "skills"/);
  assert.match(installer, /"skills", skillName/);
  assert.match(installer, /fs\.cpSync\(skillSource, target, \{ recursive: true \}\)/);
  assert.match(installer, /fs\.rmSync\(installedSkillPath\(\), \{ recursive: true, force: true \}\)/);
});

test("installer does not invoke external Skill removal or target other products", () => {
  const installer = fs.readFileSync(path.join(root, "bin", "install.js"), "utf8");
  assert.doesNotMatch(installer, /\bnpx\b|LEGACY_SKILL_NAMES|removeLegacySkills/);
  assert.doesNotMatch(installer, /bytedcloud|bytecloud|byted-postgresql|byted-supabase|byteplus-supabase/);
  assert.match(installer, /const skillName = "byteplus-postgresql";/);
});

test("npm package includes the provider-aware skill", () => {
  const skill = fs.readFileSync(path.join(root, "skills", "byteplus-postgresql", "SKILL.md"), "utf8");
  assert.match(skill, /name: byteplus-postgresql/);
  assert.match(skill, /BytePlus/);
  assert.match(skill, /BytePlus/);
  assert.match(skill, /MCP/);
  assert.ok(fs.existsSync(path.join(root, "skills", "byteplus-postgresql", "references", "provider-capabilities.md")));
});

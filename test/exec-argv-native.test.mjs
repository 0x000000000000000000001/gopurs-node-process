import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));

function resolveGopursBin() {
  if (process.env.GOPURS_BIN) {
    return process.env.GOPURS_BIN.includes("/") ? resolve(process.env.GOPURS_BIN) : process.env.GOPURS_BIN;
  }
  const siblingBin = fileURLToPath(new URL("../../gopurs/bin/gopurs", import.meta.url));
  if (existsSync(siblingBin)) {
    return siblingBin;
  }
  return "gopurs";
}

function parseRepoSpago(root) {
  const text = readFileSync(join(root, "spago.yaml"), "utf8");
  const regMatch = text.match(/registry:\s*([^\s#]+)/);
  const registry = regMatch ? regMatch[1] : "77.10.1";
  const extraPackages = new Map();
  const entryRe = /^\s{4}([a-z0-9-]+):\s*\n\s{6}path:\s*["']?([^"'\n]+)["']?/gm;
  for (const match of text.matchAll(entryRe)) {
    extraPackages.set(match[1], resolve(root, match[2].trim()));
  }
  extraPackages.set("node-process", resolve(root));
  return { registry, extraPackages };
}

function writeTestSpagoYaml(projectDir, { registry, extraPackages }) {
  const extras = [...extraPackages.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([name, dir]) => `    ${name}:\n      path: ${JSON.stringify(dir)}`)
    .join("\n");
  writeFileSync(
    join(projectDir, "spago.yaml"),
    `package:
  name: exec-argv-native-test
  dependencies:
    - arrays
    - assert
    - console
    - effect
    - node-process
    - prelude

workspace:
  packageSet:
    registry: ${registry}
  extraPackages:
${extras}
`,
  );
}

test("execArgv separates engine options from application arguments on both targets", async (t) => {
  const workspace = mkdtempSync(join(tmpdir(), "gopurs-node-process-exec-argv-"));
  let passed = false;
  t.after(() => {
    if (passed && process.env.GOPURS_TEST_KEEP_WORKSPACE !== "1") {
      rmSync(workspace, { recursive: true, force: true });
    } else if (!passed) {
      t.diagnostic(`Process fixture retained: ${workspace}`);
    }
  });

  const env = { ...process.env, GOWORK: "off" };
  for (const key of ["GOPURS_ALLOC_PROFILE", "GOPURS_COMPILER_SNAPSHOT", "GOPURS_FORCE_BUILD", "PPROF"]) {
    delete env[key];
  }

  function run(command, args, cwd, extraEnv = {}) {
    const result = spawnSync(command, args, {
      cwd,
      env: { ...env, ...extraEnv },
      encoding: "utf8",
      timeout: 180_000,
      maxBuffer: 16 * 1024 * 1024,
    });
    assert.ifError(result.error);
    assert.equal(result.status, 0, `${command} ${args.join(" ")}\n${result.stdout}\n${result.stderr}`);
    return result.stdout;
  }

  // Run the actual JS FFI in a process with one engine option and two script
  // arguments. The returned copy must not mutate the engine's own option list.
  copyFileSync(new URL("../src/Node/Process.js", import.meta.url), join(workspace, "process.mjs"));
  writeFileSync(
    join(workspace, "reference.mjs"),
    `import assert from "node:assert/strict";
import { argv, execArgv } from "./process.mjs";
assert.deepEqual(execArgv(), ["--no-warnings"]);
const copy = execArgv();
copy.push("not-an-engine-option");
assert.deepEqual(execArgv(), ["--no-warnings"]);
assert.deepEqual(argv().slice(2), ["--no-warnings", "application-argument"]);
console.log("JavaScript execArgv contract verified");
`,
  );
  assert.equal(
    run(process.execPath, ["--no-warnings", "reference.mjs", "--no-warnings", "application-argument"], workspace),
    "JavaScript execArgv contract verified\n",
  );

  const projectDir = join(workspace, "project");
  mkdirSync(join(projectDir, "src"), { recursive: true });
  copyFileSync(new URL("./fixtures/exec-argv.purs", import.meta.url), join(projectDir, "src/Main.purs"));
  writeTestSpagoYaml(projectDir, parseRepoSpago(repoRoot));

  run("spago", ["fetch"], projectDir);

  const gopursBin = resolveGopursBin();
  const profiles = [
    { name: "release", args: [] },
    { name: "dev", args: ["--dev"] },
  ];

  for (const profile of profiles) {
    await t.test(profile.name, () => {
      const outDir = join(projectDir, `output-${profile.name}`);
      const binPath = join(projectDir, `exec-argv-${profile.name}`);
      run(gopursBin, [...profile.args, "--output", outDir, "--main", "Main", "-o", binPath], projectDir);
      const output = run(binPath, ["--no-warnings", "application-argument"], projectDir, {
        NODE_OPTIONS: "--no-warnings",
      });
      assert.equal(output, "Native execArgv: empty engine options, application arguments preserved\n");
    });
  }

  passed = true;
});

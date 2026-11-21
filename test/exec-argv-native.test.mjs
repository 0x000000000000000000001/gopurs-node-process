import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, mkdirSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { delimiter, join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { findTypedCompiler } from "../../gopurs/tools/build/native-workspace.mjs";
import { corePackages, createWorkspace, prepareFixture } from "../../gopurs/tools/test-workspace.mjs";

const root = fileURLToPath(new URL("../../gopurs/", import.meta.url));
const modes = [
  { name: "js", GOPURS_JS: "1" },
  { name: "native-parallel", GOPURS_JS: "0" },
].filter(mode => !process.env.GOPURS_TEST_MODES || process.env.GOPURS_TEST_MODES.split(",").includes(mode.name));

test("execArgv separates engine options from application arguments on both targets", async t => {
  assert.ok(modes.length > 0, "GOPURS_TEST_MODES must select js or native-parallel");
  const workspace = createWorkspace();
  let completed = 0;
  t.after(() => {
    if (completed === modes.length && process.env.GOPURS_TEST_KEEP_WORKSPACE !== "1") rmSync(workspace, { recursive: true, force: true });
    else t.diagnostic(`Process fixture retained: ${workspace}`);
  });
  const typedBin = join(workspace, "typed-bin");
  mkdirSync(typedBin);
  symlinkSync(findTypedCompiler(root), join(typedBin, "purs"));
  const env = {
    ...process.env,
    PATH: [typedBin, join(root, "node_modules/.bin"), process.env.PATH].join(delimiter),
    GOWORK: "off", GOPURS_DAEMON: "0", GOPURS_RESIDENT: "0", GOPURS_RUST: "0",
    GOPURS_PREPARE_JOBS: "2", GOPURS_PBO_JOBS: "2", GOPURS_EMIT_JOBS: "2",
  };
  for (const key of ["GOPURS_ALLOC_PROFILE", "GOPURS_COMPILER_SNAPSHOT", "GOPURS_FORCE_BUILD", "PPROF"]) delete env[key];
  function run(command, args, cwd, extraEnv = {}) {
    const result = spawnSync(command, args, {
      cwd, env: { ...env, ...extraEnv }, encoding: "utf8", timeout: 120000, maxBuffer: 16 * 1024 * 1024,
    });
    assert.ifError(result.error);
    assert.equal(result.status, 0, `${command} ${args.join(" ")}\n${result.stdout}\n${result.stderr}`);
    return result.stdout;
  }

  // Run the actual JS FFI in a process with one engine option and two script
  // arguments. The returned copy must not mutate the engine's own option list.
  copyFileSync(new URL("../src/Node/Process.js", import.meta.url), join(workspace, "process.mjs"));
  writeFileSync(join(workspace, "reference.mjs"), `
import assert from "node:assert/strict";
import { argv, execArgv } from "./process.mjs";
assert.deepEqual(execArgv(), ["--no-warnings"]);
const copy = execArgv(); copy.push("not-an-engine-option");
assert.deepEqual(execArgv(), ["--no-warnings"]);
assert.deepEqual(argv().slice(2), ["--no-warnings", "application-argument"]);
console.log("JavaScript execArgv contract verified");
`);
  assert.equal(run(process.execPath, ["--no-warnings", "reference.mjs", "--no-warnings", "application-argument"], workspace),
    "JavaScript execArgv contract verified\n");

  const packages = corePackages(root);
  const source = fileURLToPath(new URL("./fixtures/exec-argv.purs", import.meta.url));
  for (const mode of modes) await t.test(mode.name, () => {
    const { directory } = prepareFixture(root, workspace, source, mode.name, packages);
    const modeEnv = { GOPURS_JS: mode.GOPURS_JS };
    run("spago", ["build", "-q", "--offline"], directory, modeEnv);
    for (const profile of ["release", "dev"]) {
      run(process.env.GOPURS_TEST_COMPILER ?? join(root, "bin/gopurs"), [`--${profile}`, "--main", "Main"], directory, modeEnv);
      const output = run("go", ["run", "-mod=readonly", "./main", "--no-warnings", "application-argument"], join(directory, "output"),
        { ...modeEnv, NODE_OPTIONS: "--no-warnings", GOPROXY: "off", GONOPROXY: "none", GOSUMDB: "off", GOTOOLCHAIN: "local" });
      assert.equal(output, "Native execArgv: empty engine options, application arguments preserved\n");
    }
    completed++;
  });
});

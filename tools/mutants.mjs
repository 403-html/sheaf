#!/usr/bin/env node
// Puts small mistakes in the changed lines. A mistake that no test finds is a problem.
// Usage: tools/mutants.mjs [go|page] [base]. The base is origin/main if you give none.
import { execFile, spawn } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, rmSync } from "node:fs";
import path from "node:path";
import { promisify } from "node:util";

const GREMLINS_VERSION = "v0.10.2";
const MAX_OUTPUT = 64 * 1024 * 1024;
const PAGE = "internal/web/static";

const root = path.resolve(import.meta.dirname, "..");
const toolFolder = path.join(root, "build/tools");
const reports = path.join(root, "build/mutants");
const gremlins = path.join(toolFolder, process.platform === "win32" ? "gremlins.exe" : "gremlins");
const runFile = promisify(execFile);
const read = async (program, args) =>
  (await runFile(program, args, { cwd: root, maxBuffer: MAX_OUTPUT })).stdout.trim();

/** Shows the output only if the program did not make a report. */
function work(program, args, report) {
  rmSync(report, { force: true });
  return new Promise((done, fail) => {
    const child = spawn(program, args, { cwd: root, stdio: ["ignore", "pipe", "pipe"] });
    let said = "";
    for (const stream of [child.stdout, child.stderr]) stream.on("data", (part) => (said += part));
    child.on("error", fail);
    child.on("close", (code) => {
      if (existsSync(report)) return done(JSON.parse(readFileSync(report, "utf8")));
      fail(new Error(`${path.basename(program)} ended with ${code} and without a report:\n${said}`));
    });
  });
}

/** The changed lines of each file, as [first, last]. A new file counts as changed. */
async function changedLines(base, pattern) {
  const from = await read("git", ["merge-base", base, "HEAD"]);
  const diff = await read("git", ["diff", "--unified=0", "--no-color", "--diff-filter=d", from, "--", pattern]);
  const files = {};
  let file = "";
  for (const line of diff.split("\n")) {
    if (line.startsWith("+++ b/")) file = line.slice("+++ b/".length);
    const [, first, count = "1"] = /^@@ \S+ \+(\d+)(?:,(\d+))? @@/.exec(line) ?? [];
    if (first && count !== "0") (files[file] ??= []).push([Number(first), Number(first) + Number(count) - 1]);
  }
  return files;
}

async function getGremlins() {
  const known = existsSync(gremlins) ? await read("go", ["version", "-m", gremlins]) : "";
  if (known.includes(`gremlins\t${GREMLINS_VERSION}`)) return;
  console.log(`Getting gremlins ${GREMLINS_VERSION}. This happens only once.`);
  mkdirSync(toolFolder, { recursive: true });
  // gremlins can need a newer Go than the app, so Go may get one for it.
  const env = { ...process.env, GOBIN: toolFolder, GOTOOLCHAIN: "auto" };
  const source = `github.com/go-gremlins/gremlins/cmd/gremlins@${GREMLINS_VERSION}`;
  await runFile("go", ["install", source], { cwd: root, env, maxBuffer: MAX_OUTPUT });
}

async function inGo(base) {
  const files = Object.keys(await changedLines(base, "*.go")).filter((file) => !file.endsWith("_test.go"));
  if (!files.length) return null;
  await getGremlins();
  const report = path.join(reports, "go.json");
  const result = await work(
    gremlins,
    ["unleash", "--diff", base, "--cross-package", "--schemata", "--coverpkg", "./...", "--output", report, "./..."],
    report,
  );
  return (result.files ?? []).flatMap(({ file_name: file, mutations }) =>
    mutations.map(({ line, status, original = "", mutated = "", type }) => ({
      file,
      line,
      status: status.toLowerCase().replaceAll(" ", ""),
      text: mutated ? `${original} -> ${mutated}` : type,
    })),
  );
}

async function inPage(base) {
  const changed = await changedLines(base, `${PAGE}/*.js`);
  const ranges = Object.entries(changed)
    .filter(([file]) => !file.includes("/fluent/"))
    .flatMap(([file, parts]) => parts.map(([first, last]) => `${file}:${first}-${last}`));
  if (!ranges.length) return null;
  const report = path.join(reports, "page.json");
  const stryker = path.join(root, "node_modules/@stryker-mutator/core/bin/stryker.js");
  const result = await work(process.execPath, [stryker, "run", "--mutate", ranges.join(",")], report);
  return Object.entries(result.files).flatMap(([file, { mutants }]) =>
    mutants.map(({ location, status, replacement }) => ({
      file,
      line: location.start.line,
      status: { survived: "lived" }[status.toLowerCase()] ?? status.toLowerCase(),
      text: `-> ${replacement.replace(/\s+/g, " ").slice(0, 80)}`,
    })),
  );
}

const FOUND = ["killed", "timeout", "timedout", "runtimedout"];
const UNTESTED = ["notcovered", "nocoverage"]; // the job of tools/coverage, so here it is only a number
const NO_MISTAKE = ["ignored", "skipped", "notviable"]; // explained, not changed, or not valid code

/** Each state that is not known counts as a problem, so nothing hides. */
function tell(name, mutants) {
  if (!mutants) {
    console.log(`${name}: no changed code`);
    return 0;
  }
  const inState = (states) => mutants.filter(({ status }) => states.includes(status));
  const bad = mutants.filter(({ status }) => ![...FOUND, ...UNTESTED, ...NO_MISTAKE].includes(status));
  for (const { file, line, text, status } of bad) console.error(`${file}:${line} ${status}: ${text}`);
  const found = inState(FOUND).length;
  const untested = inState(UNTESTED).length;
  console.log(`${name}: tests found ${found} of ${found + bad.length} mistakes. Not tested: ${untested}`);
  return bad.length;
}

const TASKS = { go: inGo, page: inPage };
const [first = "", second] = process.argv.slice(2);
const names = first in TASKS ? [first] : Object.keys(TASKS);
const base = (first in TASKS ? second : first) || "origin/main";
mkdirSync(reports, { recursive: true });
try {
  let bad = 0;
  for (const name of names) bad += tell(name, await TASKS[name](base)); // one by one, because each one takes all processors
  if (bad) throw new Error("Write a test that finds the mistake, or name the exception. See docs/development.md");
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}

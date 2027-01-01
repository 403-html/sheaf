#!/usr/bin/env node
// Lint for Go and for the page, with the rules in .golangci.yml and eslint.config.js.
import { execFile } from "node:child_process";
import { existsSync, mkdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { promisify } from "node:util";

const LINTER_VERSION = "2.16.0";
const MAX_OUTPUT = 256 * 1024 * 1024;

const PAGE = "internal/web/static";

const root = path.resolve(import.meta.dirname, "..");
const toolFolder = path.join(root, "build/tools");
const goLinter = path.join(toolFolder, process.platform === "win32" ? "golangci-lint.exe" : "golangci-lint");
const runFile = promisify(execFile);

/** Runs a program. Linters end with 1 if they find something, and that is no failure here. */
async function run(program, args, env = {}) {
  const options = { cwd: root, maxBuffer: MAX_OUTPUT, env: { ...process.env, ...env } };
  try {
    return (await runFile(program, args, options)).stdout;
  } catch (error) {
    if (error.code === 1 && error.stdout) return error.stdout;
    throw new Error(`${path.basename(program)} did not run:\n${error.stderr || error.message}`, { cause: error });
  }
}

async function getGoLinter() {
  if (existsSync(goLinter) && (await run(goLinter, ["version", "--short"])).trim() === LINTER_VERSION) return;
  console.log(`Getting golangci-lint ${LINTER_VERSION}. This happens only once.`);
  mkdirSync(toolFolder, { recursive: true });
  await run("go", ["install", `github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v${LINTER_VERSION}`], {
    GOBIN: toolFolder,
  });
}

async function findInGo() {
  await getGoLinter();
  // The same system everywhere, so each computer counts the same files.
  const system = { GOOS: "linux", GOARCH: "amd64", CGO_ENABLED: "0" };
  const text = await run(goLinter, ["run", "--output.json.path=stdout", "--show-stats=false"], system);
  return (JSON.parse(text.split("\n")[0]).Issues ?? []).map((issue) => ({
    file: issue.Pos.Filename,
    line: issue.Pos.Line,
    rule: issue.FromLinter,
    text: issue.Text,
  }));
}

async function findInPage() {
  const eslint = path.join(root, "node_modules/eslint/bin/eslint.js");
  if (!existsSync(eslint)) throw new Error("Run npm ci first. It gets the tools for development.");
  const files = JSON.parse(await run(process.execPath, [eslint, "--format=json", "."]));
  return files.flatMap(({ filePath, messages }) =>
    messages.map((message) => ({
      file: path.relative(root, filePath).replaceAll("\\", "/"),
      line: message.line,
      rule: message.ruleId ?? "parse",
      text: message.message,
    })),
  );
}

/** The parts of the page look only downwards: main, features, core, base. Features do not know each other. */
function findWrongImports(files) {
  const rank = (folder) => ({ ".": 3, core: 1, base: 0, fluent: -1 })[folder] ?? 2;
  const graph = new Map(files.map((file) => [file, importsOf(file)]));
  const wrong = [];
  for (const [file, imports] of graph)
    for (const { target, line } of imports) {
      const [from, to] = [file, target].map((name) => path.posix.dirname(path.posix.relative(PAGE, name)));
      const sideways = rank(from) === rank(to) && from !== to;
      if (rank(to) > rank(from) || sideways)
        wrong.push({
          file,
          line,
          rule: "direction",
          text: `${from} must not import ${to}. Use "page" in core/state.js`,
        });
      else if (reaches(graph, target, file))
        wrong.push({ file, line, rule: "circle", text: `${target} needs this file too` });
    }
  return wrong;
}

function importsOf(file) {
  const lines = readFileSync(path.join(root, file), "utf8").split("\n");
  return lines.flatMap((text, index) => {
    const name = /(?:^import|^\}|^export) .*?from "(\.[^"]+)"|^import "(\.[^"]+)"/.exec(text);
    return name ? [{ target: path.posix.join(path.posix.dirname(file), name[1] ?? name[2]), line: index + 1 }] : [];
  });
}

function reaches(graph, from, goal) {
  const seen = new Set();
  const open = [from];
  while (open.length) {
    const file = open.pop();
    if (file === goal) return true;
    if (seen.has(file)) continue;
    seen.add(file);
    open.push(...(graph.get(file) ?? []).map((one) => one.target));
  }
  return false;
}

/** A name that a file imports must exist there. Else the page stays empty. */
function findMissingNames(files) {
  const read = (file) => readFileSync(path.join(root, file), "utf8");
  const wrong = [];
  for (const file of files)
    for (const [, names, from] of read(file).matchAll(/^(?:import|export) \{([^}]*)\} from "(\.[^"]+)"/gm)) {
      const target = path.posix.join(path.posix.dirname(file), from);
      const text = existsSync(path.join(root, target)) ? read(target) : "";
      for (const name of names.split(",").map((part) => part.trim().split(" as ")[0]))
        if (name && !isExported(text, name))
          wrong.push({ file, line: 1, rule: "import", text: `${target} does not export ${name}` });
    }
  return wrong;
}

const isExported = (text, name) => {
  const word = name.replace("$", "\\$");
  const declared = new RegExp(`^export (?:async )?(?:const|let|function|class) \\*?${word}(?![\\w$])`, "m");
  const listed = new RegExp(`^export \\{[^}]*(?<![\\w$])${word}(?![\\w$])[^}]*\\}`, "m");
  return declared.test(text) || listed.test(text);
};

async function findStructure() {
  const files = (await listFiles(`${PAGE}/*.js`)).filter((file) => !file.includes("/fluent/"));
  return [...findWrongImports(files), ...findMissingNames(files)];
}

async function listFiles(...patterns) {
  const text = await run("git", ["ls-files", "--cached", "--others", "--exclude-standard", ...patterns]);
  return text.split("\n").filter((file) => file && existsSync(path.join(root, file)));
}

// The exceptions of ESLint, Stryker and gremlins, if they have no reason.
const UNEXPLAINED = [
  /(?:\/\/|\/\*)\s*eslint-disable(?!.* -- \S)/,
  /\/\/\s*Stryker disable(?!.*: \S)/,
  /\/\/nomutant:[\w,-]+\s*$/,
];

/** An exception without a reason is a problem too. Go has nolintlint for this. */
async function findUnexplained() {
  const files = await listFiles("*.js", "*.mjs", "*.go");
  const ours = files.filter((file) => !file.includes("/fluent/")); // a copy of another project
  return ours.flatMap((file) => {
    const lines = readFileSync(path.join(root, file), "utf8").split("\n");
    return lines.flatMap((line, index) =>
      UNEXPLAINED.some((pattern) => pattern.test(line))
        ? [{ file, line: index + 1, rule: "exception", text: "Write the reason at the end" }]
        : [],
    );
  });
}

try {
  const problems = (await Promise.all([findInGo(), findInPage(), findUnexplained(), findStructure()])).flat();
  for (const { file, line, rule, text } of problems) console.error(`${file}:${line} ${rule}: ${text}`);
  if (problems.length) throw new Error(`Problems: ${problems.length}`);
  console.log("Lint is fine");
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}

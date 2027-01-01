import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { toastBox } from "../static/base/ui.js";
import { listen, scan } from "../static/core/scan.js";
import { app, page } from "../static/core/state.js";
import { button, start } from "./mails.js";
import { server } from "./setup.js";

const pass = (time) => vi.advanceTimersByTimeAsync(time);
const said = () => (toastBox.hidden ? "" : toastBox.querySelector(".said").textContent);
const offline = () => {
  throw new Error("no connection");
};
let scans = 0;
let result = {};
beforeEach(() => {
  vi.useFakeTimers();
  scans = 0;
  result = { errors: [] };
  for (const name of ["renderTop", "renderList", "renderSide"]) page[name] = () => {};
  page.refresh = async () => {};
  page.scan = scan;
  server.progress = () => "";
  server.scan = () => {
    scans++;
    return result;
  };
  start();
  toastBox.hidden = true;
  return () => vi.useRealTimers();
});

test("a check by the user says what came, or that nothing is new", async () => {
  result = { errors: [], new: 2, archived: 1 };
  await scan();
  assert.match(said(), /2 new.*1 archived/);
  result = { errors: [] };
  await scan();
  assert.equal(said(), "No new mail");
});

test("a quiet check tells only good news", async () => {
  await scan(true);
  assert.equal(said(), "");
  result = { errors: ["Work: no answer"] };
  await scan(true);
  assert.equal(said(), "");
  server.scan = offline;
  await scan(true);
  assert.equal(said(), "");
  result = { errors: [], new: 1 };
  server.scan = () => result;
  await scan(true);
  assert.match(said(), /1 new/);
});

test("a failed check of the user says why, and Try again works", async () => {
  result = { errors: ["Work: no answer"] };
  await scan();
  assert.deepEqual([said(), toastBox.className], ["Work: no answer", "bad"]);
  result = { errors: [], new: 1 };
  button(toastBox, "Try again").click();
  await pass(0);
  assert.equal(scans, 2);
  assert.match(said(), /1 new/);
});

test("news during a check brings one more check, and a second click does not", async () => {
  const finish = [];
  server.scan = () => {
    scans++;
    return new Promise((done) => finish.push(() => done(result)));
  };
  const first = scan();
  await pass(0);
  scan();
  scan("again");
  scan("again");
  assert.equal(scans, 1);
  finish.shift()();
  await pass(0);
  assert.equal(scans, 2);
  finish.shift()();
  await first;
  await pass(0);
  assert.equal(scans, 2);
  assert.equal(app.scanning, false);
});

test("without an account there is nothing to check", async () => {
  app.state.accounts = [];
  await scan();
  assert.equal(scans, 0);
});

test("while the first mails load, the page shows what is there, but leaves forms alone", async () => {
  let refreshed = 0;
  page.refresh = async () => void refreshed++;
  let finish = null;
  server.scan = () => new Promise((done) => (finish = () => done(result)));
  let part = 0;
  server.progress = () => `Work: reading ${++part} of 9`;
  const done = scan(true);
  await pass(100);
  assert.equal(refreshed, 1);
  app.maker = {};
  await pass(5000);
  assert.equal(refreshed, 1);
  app.maker = null;
  await pass(1500);
  assert.ok(refreshed > 1);
  finish();
  await done;
});

test("new mail at the server starts a check, and a lost connection only waits", async () => {
  const asked = [];
  const waiting = [];
  const { fetch } = globalThis;
  globalThis.fetch = (path, options) => {
    if (!path.includes("news?")) return fetch(path, options);
    asked.push(path.split("=")[1]);
    return new Promise((done, fail) => waiting.push({ say: (number) => done(Response.json(number)), fail }));
  };
  const say = async (number) => {
    waiting.shift().say(number);
    await pass(1500);
  };
  const checks = vi.spyOn(page, "scan");
  listen(); // it never ends
  await say(0);
  await say(0);
  assert.equal(checks.mock.calls.length, 0, "the first number and the same number are no news");
  await say(1);
  assert.deepEqual(checks.mock.calls, [["again"]], "news during a check needs one more");
  waiting.shift().fail(new Error("no connection"));
  await pass(29000);
  assert.deepEqual(asked, ["-1", "0", "0", "1"]);
  await pass(1000);
  assert.equal(asked.length, 5);
  assert.equal(checks.mock.calls.length, 1);
  globalThis.fetch = fetch;
});

// New mail since the last visit: a mark in the menu, a mark on the row, and a line under the new rows.
import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { GROUP } from "../static/base/values.js";
import { loadMails, refresh, showPage } from "../static/core/load.js";
import { flag } from "../static/core/marks.js";
import { loadState } from "../static/core/queue.js";
import { app, page } from "../static/core/state.js";
import { renderSide } from "../static/frame/side.js";
import { render, renderList } from "../static/list/list.js";
import { visit as seen } from "../static/reader/open.js";
import { group, mail, start, usual, visit } from "./mails.js";
import { server } from "./setup.js";

const list = document.querySelector("#list");
let posts = [];
let box = {};
const person = (key, unread, last) =>
  group(
    GROUP.PEOPLE,
    { 1: 3 },
    { key, name: key, sender: `${key}@y.example`, unread: { 1: unread }, last: { 1: last } },
  );
const bank = () => group(GROUP.PROTECTED, { 1: 3 }, { key: "bank", reasons: ["Bank"], unread: { 1: 3 } });
const mark = (address) =>
  document.querySelector(`#side a[href="#${encodeURIComponent(address)}"] .arrived`)?.textContent ?? "";
const rows = () => [...list.querySelectorAll(".row.click")];
const marked = () => rows().filter((row) => row.querySelector(".arrived")).length;
const lines = () => rows().flatMap((row, i) => (row.querySelector(".recent") ? [i] : []));
const open = async (address) => {
  visit(address);
  await showPage();
};
beforeEach(async () => {
  vi.useFakeTimers();
  posts = [];
  box = {
    rows: [person("a", 2, 90), person("b", 1, 80), person("c", 0, 70), bank()],
    fresh: { a: { 1: 2 }, b: { 1: 1 }, bank: { 1: 3 } },
    since: { a: { 1: 10 }, b: { 1: 10 }, bank: { 1: 10 } },
    newest: 99,
    builtins: [{ name: "Bank" }],
  };
  start();
  app.state = null;
  Object.assign(app, { request: 0, inside: { at: "" } });
  Object.assign(page, {
    renderMe() {},
    renderTop() {},
    renderRead() {},
    close() {},
    async applyLang() {},
    ...{ renderSide, renderList, render, loadState, loadMails, refresh, showPage, visit: seen },
  });
  server.state = () => structuredClone(usual(box));
  server.pref = server.flag = () => null;
  server.mails = () => structuredClone({ items: box.mails ?? [], total: box.mails?.length ?? 0, keys: {} });
  server.visit = (place) => void posts.push(place);
  visit("inbox");
  await refresh();
  return async () => {
    await vi.runOnlyPendingTimersAsync(); // the last clicks go out
    vi.useRealTimers();
  };
});

test("the menu counts new mail until the user opens the group", async () => {
  assert.deepEqual([mark("g/6"), mark("g/2/Bank")], ["3", "3"]);
  assert.deepEqual(posts, [], "Whole inbox is no visit of a group");
  await open("g/6");
  assert.deepEqual([mark("g/6"), mark("g/2/Bank")], ["", "3"]);
  assert.deepEqual(posts, [{ Places: ["6@1"], Newest: 99 }]);
  await open("g/2/Bank");
  assert.deepEqual(posts[1].Places, ["2/Bank@1"], "each protected group is its own place");
});

test("new senders are first, with a line under them, until the next visit", async () => {
  await open("g/6");
  assert.equal(marked(), 2);
  assert.deepEqual(lines(), [1]);
  assert.match(rows()[1].textContent, /Above are recent mails/);
  await open("inbox");
  await open("g/6");
  assert.equal(marked(), 0);
  assert.deepEqual(lines(), []);
});

test("new mails of an open group are above the line, and a mail that is read leaves it", async () => {
  await open("g/6");
  box.mails = [mail(12, { seen: false }), mail(11, { seen: false }), mail(9), mail(8)];
  await open("key/a");
  assert.deepEqual(lines(), [1]);
  flag([11], true, true);
  renderList();
  assert.deepEqual(lines(), [0]);
  flag([12], true, true);
  renderList();
  assert.deepEqual(lines(), []);
});

test("a page in the background is not a visit", async () => {
  const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  await open("g/6");
  assert.deepEqual(posts, []);
  hidden.mockRestore();
  document.dispatchEvent(new Event("visibilitychange"));
  assert.equal(posts.length, 1);
  assert.equal(marked(), 2);
});

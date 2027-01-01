// Boxes in front of the rows: one action for many groups or mails.
import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { GROUP } from "../static/base/values.js";
import { app, chosen, page } from "../static/core/state.js";
import { rowMenu } from "../static/frame/menus.js";
import { renderList } from "../static/list/list.js";
import { bulk } from "../static/list/tables.js";
import { builtin, button, group, mail, start, visit } from "./mails.js";

const list = document.querySelector("#list");
const title = () => list.querySelector(".bar h1").textContent;
const rows = () => [...list.querySelectorAll(".row")];
const tick = (i) => rows()[i].querySelector(".tick").click();
const all = () => list.querySelector(".th .tick");
const actions = () => [...list.querySelectorAll(".bar button")].map((one) => one.getAttribute("aria-label"));
const waiting = () => app.queue.map(({ step }) => step);
const box = () => document.querySelector("dialog.box");
const some = (number, more) =>
  ["a", "b", "c"].map((name) =>
    group(number, { 1: 2 }, { key: number + name, name, sender: `${name}@y.example`, ...more }),
  );
const open = (number, more) => {
  app.state.rows = some(number, more);
  visit("g/" + number);
  renderList();
};
beforeEach(() => {
  vi.useFakeTimers();
  start({ builtins: [builtin("Bank"), builtin("HR")] });
  Object.assign(page, { renderList, rowMenu, bulk, render: renderList });
  for (const name of ["renderSide", "renderTop", "renderRead", "visit", "close"]) page[name] = () => {};
  return () => {
    vi.clearAllTimers();
    vi.useRealTimers();
  };
});

test("each list has a box in each row and one for all", () => {
  for (const number of [1, 2, 3, 4, 6, 7]) {
    open(number, { reasons: number === GROUP.PROTECTED ? ["Bank"] : [] });
    assert.equal(list.querySelectorAll(".row .tick").length, rows().length, number);
    assert.ok(all());
  }
  app.mails = { items: [mail(1), mail(2)], total: 2 };
  for (const address of ["inbox", "unread", "starred", "g/5"]) {
    visit(address);
    renderList();
    assert.equal(list.querySelectorAll(".row .tick").length, 2, address);
    assert.ok(all());
  }
});

test("a box selects its row and does not open it", () => {
  open(GROUP.PATTERNS, { pattern: "order *" });
  tick(0);
  tick(1);
  assert.equal(title(), "2 selected");
  assert.equal(decodeURIComponent(location.hash), "#g/3");
  const texts = rowMenu(app.state.rows[0]).map((item) => item.text);
  assert.ok(texts.includes("Archive once") && !texts.includes("Open"), "the menu works for both");
});

test("the box for all selects all, and clears a part", () => {
  open(GROUP.PATTERNS, { pattern: "order *" });
  all().click();
  assert.equal(title(), "3 selected");
  all().click();
  assert.equal(title(), "Patterns");
  tick(0);
  assert.equal(all().indeterminate, true);
  all().click();
  assert.equal(title(), "Patterns");
});

test("one click sends one step for each row, and the rows leave at once", () => {
  open(GROUP.PATTERNS, { pattern: "order *" });
  tick(0);
  tick(2);
  button(list, "Archive once").click();
  assert.equal(rows().length, 1);
  assert.deepEqual(
    waiting().map((step) => [step.key, step.action]),
    [
      ["3a", "once"],
      ["3c", "once"],
    ],
  );
  assert.equal(chosen.size, 0);
});

test("the selected rows move to a group together", () => {
  open(GROUP.PEOPLE);
  tick(0);
  tick(1);
  button(list, "Change group").click();
  button(document.querySelector("#menu"), "Bank").click();
  assert.deepEqual(
    waiting().map((step) => [step.sender, step.to]),
    [
      ["a@y.example", "Bank"],
      ["b@y.example", "Bank"],
    ],
  );
  assert.equal(rows().length, 1);
});

test("only actions that fit all rows show", () => {
  const shown = (number, more) => {
    open(number, more);
    all().click();
    return actions().join();
  };
  assert.doesNotMatch(shown(GROUP.PROTECTED, { reasons: ["Bank"] }), /spam/i);
  assert.doesNotMatch(shown(GROUP.SUSPICIOUS), /Archive/);
  assert.match(shown(GROUP.SPAM), /Not spam.*Delete/);
  assert.match(shown(GROUP.PATTERNS, { pattern: "order *" }), /Archive always/);
  assert.doesNotMatch(shown(GROUP.PEOPLE), /Archive always/);
});

test("spam for people asks, and Cancel keeps the selection", async () => {
  open(GROUP.PEOPLE);
  tick(0);
  tick(1);
  const spam = () => list.querySelector('.bar [aria-label*="pam"]').click();
  spam();
  button(box(), "Cancel").click();
  await vi.advanceTimersByTimeAsync(0);
  assert.equal(title(), "2 selected");
  assert.deepEqual(waiting(), []);
  spam();
  button(box(), "Spam always").click();
  await vi.advanceTimersByTimeAsync(0);
  assert.deepEqual(
    waiting().map((step) => [step.rule.Sender, step.rule.Spam]),
    [
      ["a@y.example", true],
      ["b@y.example", true],
    ],
  );
});

test("a pattern with mail that looks protected has a mark that says why", () => {
  open(GROUP.PATTERNS, { pattern: "order *", locked: 2, locks: ["Bank"], lockedBy: ["mybank.example"] });
  const [mark] = list.querySelectorAll(".lock");
  assert.match(mark.dataset.tip, /2 of these mails\. They look like: Bank \(mybank\.example\)/);
});

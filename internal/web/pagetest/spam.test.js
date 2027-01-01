import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { GROUP } from "../static/base/values.js";
import { rowTools, toSpam } from "../static/core/decide.js";
import { app, page } from "../static/core/state.js";
import { mailMenu, rowMenu } from "../static/frame/menus.js";
import { button, group, start } from "./mails.js";

const question = () => document.querySelector("dialog.box");
const isSpam = (text) => /spam/i.test(text);
const textsOf = (items) => items.map((item) => item.text);
const tools = (row) => rowTools(row).map((tool) => tool.item.text);
const mailIn = (number) => ({ id: 1, key: "a", group: number, account: 1, addr: "news@shop.example", seen: true });

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "setInterval"] }); // the queue must not go to the server
  for (const name of ["close", "renderTop", "renderSide", "renderList", "renderRead", "render"]) page[name] = () => {};
  start();
  return () => vi.useRealTimers();
});

test("a protected group never offers spam", () => {
  const safe = group(GROUP.PROTECTED, { 1: 2 }, { reasons: ["Bank"] });
  app.state.rows = [safe];
  assert.ok(textsOf(rowMenu(safe)).some((text) => /archive/i.test(text)));
  for (const texts of [tools(safe), textsOf(rowMenu(safe)), textsOf(mailMenu(mailIn(GROUP.PROTECTED)))])
    assert.ok(texts.length > 1 && !texts.some(isSpam), texts.join());
  rowTools(safe)
    .find((tool) => tool.item.icon === "tag")
    .click();
  const menu = document.querySelector("#menu").textContent;
  assert.ok(/Patterns/.test(menu) && !isSpam(menu), menu);
});

test("all other groups offer spam", () => {
  for (const number of [GROUP.PATTERNS, GROUP.PEOPLE, GROUP.MIXED, GROUP.SINGLE]) {
    const row = group(number, { 1: 2 }, { pattern: number === GROUP.PATTERNS ? "sale **" : "" });
    app.state.rows = [row];
    assert.ok(tools(row).some(isSpam), `the list of ${number}`);
    assert.ok(textsOf(mailMenu(mailIn(number))).some(isSpam), `a mail of ${number}`);
  }
});

test("spam leaves out the protected mails of a selection", () => {
  app.mails = {
    items: [
      { ...mailIn(GROUP.PEOPLE), id: 1 },
      { ...mailIn(GROUP.PROTECTED), id: 2 },
    ],
    total: 2,
  };
  toSpam([1, 2]);
  assert.deepEqual(app.queue[0].step, { do: "spam", ids: [1] });
  app.queue = [];
  toSpam([2]);
  assert.deepEqual(app.queue, []);
});

const ban = (row) =>
  rowTools(row)
    .find((tool) => isSpam(tool.item.text))
    .click();

test("spam for all mail of a person asks first, and Cancel changes nothing", async () => {
  const row = group(GROUP.PEOPLE, { 1: 2, 2: 1 });
  app.state.rows = [row];
  ban(row);
  assert.match(question().textContent, /3/);
  button(question(), "Cancel").click();
  await vi.waitFor(() => assert.equal(question(), null));
  assert.deepEqual(app.queue, []);
  ban(row);
  button(question(), "Spam always").click();
  await vi.waitFor(() => assert.equal(app.queue.length, 1));
  const { step } = app.queue[0];
  assert.deepEqual([step.do, step.seen, step.rule.Sender, step.rule.Spam], ["rule", 3, "news@shop.example", true]);
});

test("without the question in the settings, one click is enough", async () => {
  app.state.prefs.look = JSON.stringify({ ask: false });
  const row = group(GROUP.PEOPLE, { 1: 2 });
  app.state.rows = [row];
  ban(row);
  await vi.waitFor(() => assert.equal(app.queue.length, 1));
  assert.equal(question(), null);
});

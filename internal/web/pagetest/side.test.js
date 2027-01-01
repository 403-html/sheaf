import assert from "node:assert/strict";
import { beforeEach, test } from "vitest";

import { GROUP } from "../static/base/values.js";
import { app, page } from "../static/core/state.js";
import { renderSide } from "../static/frame/side.js";
import { group, start } from "./mails.js";

beforeEach(() => {
  page.renderMe = () => {};
  const builtins = [{ name: "Bank" }, { name: "Health" }, { name: "School", off: true }, { name: "People" }];
  start({ builtins, rows: [group(GROUP.PROTECTED, { 1: 9, 2: 5 }, { reasons: ["Bank"] })] });
});
const draw = (selector) => {
  renderSide();
  return [...document.querySelectorAll("#side " + selector)].map((line) => line.textContent);
};

test("a protected group stays in the menu with 0, but not if it is off", () => {
  assert.deepEqual(draw(".kind"), ["Bank14", "Health0"]);
  app.state.rows = [];
  assert.deepEqual(draw(".kind"), ["Bank0", "Health0"]);
});

test("a group that is off shows while it has mail", () => {
  app.state.rows.push(group(GROUP.PROTECTED, { 1: 1 }, { reasons: ["School"] }));
  assert.deepEqual(draw(".kind"), ["Bank14", "Health0", "School1"]);
});

test("the numbers are of the chosen account", () => {
  app.account = 2;
  assert.deepEqual(draw(".kind"), ["Bank5", "Health0"]);
});

test("the open group is the only marked line", () => {
  location.hash = "#" + encodeURIComponent("g/2/Bank");
  assert.deepEqual(draw('[aria-current="page"]'), ["Bank14"]);
});

test("the protected groups fold away, but not on the page of one of them", () => {
  app.state.prefs.kinds = "0";
  assert.deepEqual(draw(".kind"), []);
  location.hash = "#" + encodeURIComponent("g/2/Bank");
  assert.equal(draw(".kind").length, 2);
});

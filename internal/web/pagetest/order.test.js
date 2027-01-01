import assert from "node:assert/strict";
import { beforeEach, test } from "vitest";

import { guarded } from "../static/core/groups.js";
import { app, page } from "../static/core/state.js";
import { focusGrip, groupUnits } from "../static/rules/order.js";
import { start } from "./mails.js";
import { server } from "./setup.js";

const ROW = 20; // pixels: happy-dom has no layout, so each line gets its place here
const list = document.querySelector("#list");
const lines = (unit) => [...list.querySelectorAll(`[data-unit="${unit}"]`)];
const ids = (unit) => lines(unit).map((line) => line.dataset.id);
const grip = (unit, id) => list.querySelector(`[data-unit="${unit}"][data-id="${id}"] .grip`);
function draw() {
  const scroll = document.createElement("div");
  scroll.className = "scroll";
  scroll.append(...groupUnits());
  list.replaceChildren(scroll);
  for (const unit of ["groups", "kinds"])
    lines(unit).forEach((line, i) => {
      line.getBoundingClientRect = () => new DOMRect(0, i * ROW, 100, ROW);
    });
  app.dragged?.mark();
}
const press = (node, key) => node.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
const pointer = (type, clientY = 0, target = window) =>
  target.dispatchEvent(new PointerEvent(type, { clientY, button: 0, bubbles: true }));
const lift = (unit, id, clientY) => {
  pointer("pointerdown", 0, grip(unit, id));
  pointer("pointermove", clientY);
};

beforeEach(() => {
  Object.assign(page, { render: draw, renderList: draw });
  server.pref = () => null;
  const rule = (name) => ({ name, off: false, also: [], except: [], terms: {}, default: true });
  start({ builtins: ["Security", "HR", "Bank", "People", "Suspicious", "Starred"].map(rule) });
  draw();
});

test("Patterns stays first and has no handle, and stars are no group", () => {
  assert.equal(list.querySelector(".scroll").firstChild.className, "pinned");
  assert.equal(list.querySelector(".pinned .grip"), null);
  assert.deepEqual(ids("groups"), ["6", "2", "1", "4", "5", "7"]);
  assert.deepEqual(ids("kinds"), ["Security", "HR", "Bank"]);
});

test("the arrow keys move a group, and the focus stays on it", () => {
  press(grip("groups", 6), "ArrowDown");
  assert.deepEqual(ids("groups"), ["2", "6", "1", "4", "5", "7"]);
  assert.equal(document.activeElement, grip("groups", 6));
  press(grip("groups", 6), "ArrowUp");
  press(grip("groups", 6), "ArrowUp");
  assert.deepEqual(ids("groups"), ["6", "2", "1", "4", "5", "7"], "the first one cannot go higher");
  press(grip("groups", 5), "ArrowDown");
  press(grip("groups", 5), "ArrowDown");
  assert.deepEqual(ids("groups"), ["6", "2", "1", "4", "7", "5"], "the last one cannot go lower");
});

test("a moved group shows a line at its new place, and lands there", () => {
  lift("kinds", "Bank", 2);
  assert.ok(lines("kinds")[0].classList.contains("drop-before"));
  assert.ok(lines("kinds")[2].classList.contains("lifted"));
  assert.deepEqual(ids("kinds"), ["Security", "HR", "Bank"], "nothing moves before the button is up");
  pointer("pointerup");
  assert.deepEqual(ids("kinds"), ["Bank", "Security", "HR"]);
  assert.deepEqual(guarded(), ["Bank", "Security", "HR"], "the menu has the same order");
  assert.equal(list.querySelector(".lifted, .drop-before, .drop-after"), null);
  assert.equal(document.body.classList.contains("dragging"), false);
});

test("the line stays after a redraw, and a group can go to the end", () => {
  lift("kinds", "Security", 3 * ROW);
  draw();
  assert.ok(lines("kinds")[2].classList.contains("drop-after"));
  assert.ok(lines("kinds")[0].classList.contains("lifted"));
  pointer("pointerup");
  assert.deepEqual(ids("kinds"), ["HR", "Bank", "Security"]);
});

test("Escape and a click without a move change nothing", () => {
  lift("kinds", "Bank", 2);
  press(document.body, "Escape");
  pointer("pointerup");
  pointer("pointerdown", 0, grip("kinds", "Bank"));
  pointer("pointerup");
  assert.deepEqual(ids("kinds"), ["Security", "HR", "Bank"]);
  assert.equal(app.state.prefs.order, undefined);
  assert.equal(app.dragged, null);
});

test("the order of the groups and of the protected groups are saved together", () => {
  press(grip("kinds", "HR"), "ArrowUp");
  press(grip("groups", 2), "ArrowUp");
  assert.deepEqual(JSON.parse(app.state.prefs.order), {
    kinds: ["HR", "Security", "Bank"],
    groups: [2, 6, 1, 4, 5, 7],
  });
  focusGrip("kinds", "gone"); // no error
});

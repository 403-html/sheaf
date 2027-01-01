import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { actions, iconBtn, toolLine } from "../static/base/ui.js";
import { app, page } from "../static/core/state.js";
import { address } from "../static/frame/menus.js";
import { renderRead } from "../static/reader/reader.js";
import { button, content, mail, start } from "./mails.js";

const BUTTON = 40;
const menu = document.querySelector("#menu");
const tip = document.querySelector("#tip");
page.address = address;
let fit = null;
let width = 0;
let ran = [];
// There is no layout here, so each button that shows counts 40 pixels.
const measured = (draw) => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(run) {
        fit = run;
      }
      observe() {}
    },
  );
  const line = draw();
  vi.unstubAllGlobals();
  Object.defineProperties(line, {
    clientWidth: { get: () => width },
    scrollWidth: { get: () => shown(line).filter((text) => text !== "|").length * BUTTON },
  });
  return line;
};
const lineOf = (groups, leaving) =>
  measured(() => {
    const line = toolLine(groups, leaving);
    document.body.append(line);
    return line;
  });
const shown = (line) =>
  [...line.children].filter((node) => !node.hidden).map((node) => node.getAttribute("aria-label") ?? "|");
const resize = (buttons) => {
  width = buttons * BUTTON;
  fit();
};
const tool = (text, look) => iconBtn("star", text, () => ran.push(text), look);
beforeEach(() => (ran = []));

test("buttons without space go to the menu, one after the other, and come back", () => {
  const [one, two, three, four] = ["One", "Two", "Three", "Four"].map((text) => tool(text));
  const line = lineOf([[one, false], [[two, three]], null, four], [[three, null], two, one]);
  assert.ok(!shown(line).includes("More"), "no menu before the first measure");
  resize(4);
  assert.deepEqual(shown(line), ["One", "|", "Two", "Three", "|", "Four"]);
  resize(3);
  assert.deepEqual(shown(line), ["One", "|", "Four", "More"], "the menu button needs space too");
  resize(4);
  assert.deepEqual(shown(line), ["One", "|", "Two", "Three", "|", "Four"]);
  resize(0);
  assert.deepEqual(shown(line), ["Four", "More"], "what is not in the order never leaves");
});

test("the menu has the hidden buttons, with a line between their groups, and runs them", () => {
  const [zero, one, two, three, four] = ["Zero", "One", "Two", "Three", "Four"].map((text) =>
    tool(text, text === "Two" ? "lit" : ""),
  );
  const line = lineOf([[zero, null], one, [two, three], four], [one, two, three]);
  assert.equal(line.className, "acts-all");
  resize(3);
  const more = button(line, "More");
  assert.equal(more.getAttribute("aria-haspopup"), "menu");
  assert.match(more.querySelector("use").getAttribute("href"), /#more$/);
  more.dispatchEvent(new Event("pointerover", { bubbles: true }));
  assert.equal(tip.hidden, false);
  // After a click with the mouse, the focus is not visible, so it does not hide the tip.
  menu.addEventListener("focusin", (event) => event.stopPropagation(), { once: true });
  more.click();
  assert.equal(tip.hidden, true, "the tip does not stay below the menu");
  assert.deepEqual(
    [...menu.children].map((item) => [item.textContent, item.classList.contains("line-top")]),
    [
      ["One", false],
      ["Two✓", true],
      ["Three", false],
    ],
  );
  button(menu, "Three").click();
  assert.deepEqual(ran, ["Three"]);
});

test("in the bar above a mail, answer and move stay the longest", () => {
  start({});
  app.maker = null;
  app.current = mail(1, { body: content({ to: ["a@x.example"] }) });
  renderRead();
  const line = measured(() => {
    document.querySelector("#read").dataset.stamp = "";
    renderRead();
    return document.querySelector("#read .acts-all");
  });
  const left = [];
  for (let buttons = 20; buttons > 0; buttons--) {
    resize(buttons);
    left.push(...[...line.querySelectorAll("button[hidden]")].filter((one) => !left.includes(one)));
  }
  assert.deepEqual(
    left.map((one) => one.getAttribute("aria-label")).filter((text) => text !== "More"),
    [
      "Change group",
      "Make a pattern",
      "Not a person",
      "Print",
      "Mark unread",
      "Forward",
      "Reply",
      "Archive",
      "Spam",
      "Delete",
    ],
  );
});

test("a choice in the menu can open another menu at the same button", () => {
  const first = iconBtn("star", "Groups", (event) => actions(event.currentTarget, [{ icon: "bank", text: "Bank" }]));
  const line = lineOf([first], [first]);
  resize(0);
  button(line, "More").click();
  menu.hidePopover = () => menu.dispatchEvent(Object.assign(new Event("beforetoggle"), { newState: "closed" }));
  button(menu, "Groups").click();
  delete menu.hidePopover;
  assert.ok(button(menu, "Bank"));
});

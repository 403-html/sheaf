import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { flag } from "../static/core/marks.js";
import { readAll } from "../static/core/read.js";
import { app, page } from "../static/core/state.js";
import { hintBox, placeHint } from "../static/frame/hints.js";
import { mailMenu } from "../static/frame/menus.js";
import { renderSide, renderTop } from "../static/frame/side.js";
import "../static/keys.js";
import { renderList } from "../static/list/list.js";
import { settings } from "../static/settings/settings.js";
import { button, group, mail, start, visit } from "./mails.js";
import { server } from "./setup.js";

const list = document.querySelector("#list");
const row = (i) => list.querySelectorAll(".row.mail")[i];
let sent = [];
beforeEach(() => {
  sent = [];
  for (const name of ["renderMe", "renderSide", "renderRead", "refresh", "loadState"]) page[name] = () => {};
  Object.assign(page, { render: renderList, renderList, renderTop, mailMenu });
  server.flag = (change) => void sent.push(change);
  start({ rows: [group(6, { 1: 3 }, { key: "a", starred: { 1: 1 }, unread: { 1: 2 } })] });
  app.marks.clear();
  const unread = { seen: false };
  app.mails = { items: [mail(11, { flagged: true, ...unread }), mail(12, unread), mail(13)], total: 3 };
  visit("inbox");
  renderList();
});

test("a star can go away but not come new", () => {
  assert.ok(button(row(0), "Remove star"));
  assert.equal(button(row(1), "Star"), undefined);
});

test("a removed star changes the number at once, and can come back", async () => {
  const number = () => app.state.rows[0].starred[1] ?? 0;
  button(row(0), "Remove star").click();
  assert.equal(number(), 0);
  button(row(0), "Star").click();
  assert.equal(number(), 1);
  await vi.waitFor(() => assert.deepEqual(sent, [{ IDs: [11], Seen: false, On: true }]));
});

test("with the switch in the settings, new stars are possible", () => {
  app.state.prefs.look = JSON.stringify({ stars: true });
  renderList();
  assert.ok(button(row(1), "Star"));
});

test("all mails of a list can be marked as read, and undo marks the same mails as unread", async () => {
  server["read/all"] = () => [11, 12];
  await readAll({ Key: "a" });
  flag([11, 12], true, true); // the new list of the server
  button(document.querySelector("#toast"), "Undo").click();
  assert.deepEqual(
    app.mails.items.map((one) => one.seen),
    [false, false, true],
  );
  await vi.waitFor(() => assert.deepEqual(sent.at(-1), { IDs: [11, 12], Seen: true, On: false }));
});

test("the menu and the key s follow the same rule", () => {
  const star = () => mailMenu(app.mails.items[1]).some((item) => item.icon === "star");
  const press = () => document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "s", bubbles: true }));
  app.cursor = 1;
  press();
  assert.deepEqual([star(), app.marks.size], [false, 0]);
  app.state.prefs.look = JSON.stringify({ stars: true });
  press();
  assert.deepEqual([star(), app.mails.items[1].flagged], [true, true]);
});

test("the switch for starred mail changes its rule on the server", async () => {
  let saved = null;
  server.builtin = (change) => {
    saved = change;
    return {};
  };
  Object.assign(app.state, { builtins: [{ name: "Starred", off: false }], sites: { on: false } });
  list.replaceChildren(...settings("layout"));
  const keep = list.querySelector('[data-word="stars-keep"]');
  assert.equal(keep.getAttribute("aria-checked"), "true");
  keep.click();
  await vi.waitFor(() => assert.deepEqual([saved?.Name, saved?.off], ["Starred", true]));
});

test("two hints show one time each: the whole inbox, then the starred mail", () => {
  server.pref = () => null;
  renderSide();
  const hint = () => {
    placeHint();
    return hintBox.hidden ? "" : hintBox.textContent;
  };
  assert.match(hint(), /^Whole inbox/);
  button(hintBox, "OK").click();
  assert.match(hint(), /^1 starred/);
  button(hintBox, "Review").click();
  assert.equal(location.hash, "#starred");
  assert.equal(hint(), "");
});

test("without starred mail there is no second hint", () => {
  app.state.prefs.intro = "1";
  app.state.rows[0].starred = {};
  renderSide();
  placeHint();
  assert.equal(hintBox.hidden, true);
});

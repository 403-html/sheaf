import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { GROUP } from "../static/base/values.js";
import { look } from "../static/core/look.js";
import { app, page } from "../static/core/state.js";
import { mailMenu } from "../static/frame/menus.js";
import { renderSide } from "../static/frame/side.js";
import { settings } from "../static/settings/settings.js";
import { account, group, mail, start, visit } from "./mails.js";
import { server } from "./setup.js";

const show = () => document.querySelector("#list").replaceChildren(...settings("layout"));
const line = (word) => document.querySelector(`#list [data-word="${word}"]`);
beforeEach(() => {
  for (const name of ["render", "renderList", "renderSide", "renderRead", "renderTop"]) page[name] = () => {};
  page.renderList = show;
  page.render = show;
  start({ sites: { on: false }, builtins: [{ name: "Starred" }] });
});

test("the question before spam is on, and the switch turns it off and saves it", async () => {
  let saved = null;
  server.pref = (change) => void (saved = change);
  show();
  assert.equal(line("ask").getAttribute("aria-checked"), "true");
  line("ask").click();
  await vi.waitFor(() => assert.equal(saved?.Name, "look"));
  assert.equal(JSON.parse(saved.Value).ask, false);
  assert.equal(look().ask, false);
  show();
  assert.equal(line("ask").getAttribute("aria-checked"), "false");
  assert.equal(app.state.prefs.look, saved.Value);
});

const folder = (name, role = "") => ({ name, role, local: !role });
const withFolders = () => {
  const roles = ["Sent", "Drafts", "Archive", "Trash"].map((name) => folder(name, name.toLowerCase()));
  app.state.accounts = [account(1, "Work", { folders: [...roles, folder("Shops")] })];
  app.state.rows = [group(GROUP.SPAM, { 1: 1 })];
  page.renderMe = () => {};
  page.render = () => {
    show();
    renderSide();
  };
  server.pref = () => null;
  page.render();
};
const names = () => [...document.querySelectorAll("#side a.nav .name")].map((name) => name.textContent);
const folders = () => document.querySelector("#side .folders-all");

test("each line of the menu has a switch, and the groups always stay", () => {
  withFolders();
  const before = names();
  for (const [name, isOn] of Object.entries({
    "Whole inbox": true,
    Sent: true,
    Drafts: true,
    Archive: false,
    Trash: false,
  }))
    assert.equal(before.includes(name), isOn, name);
  assert.ok(before.includes("Spam") && before.indexOf("Spam") < before.indexOf("Whole inbox"));
  assert.equal(folders(), null);
  const all = ["inbox", "unread", "starred", "sent", "drafts", "archive", "trash", "unsub", "folders"];
  assert.equal(document.querySelectorAll("#list [data-line]").length, all.length);
  const isOn = (key) => document.querySelector(`#list [data-line="${key}"]`).getAttribute("aria-checked") === "true";
  const click = (key) => document.querySelector(`#list [data-line="${key}"]`).click();
  for (const key of all.filter((one) => !isOn(one))) click(key);
  assert.ok(names().includes("Archive") && names().includes("Trash"));
  assert.match(folders().textContent, /Shops/);
  assert.doesNotMatch(folders().textContent, /Sent|Trash/, "these have their own line");
  for (const key of all) click(key);
  assert.equal(names().at(-1), "Spam");
  assert.equal(document.activeElement.dataset.line, "folders", "the focus stays on the switch");
});

test("archived mail can go back to the inbox", () => {
  withFolders();
  visit("archive");
  const texts = mailMenu(mail(1, { group: GROUP.OTHER })).map((item) => item.text);
  assert.ok(texts.includes("Move to inbox"), texts.join());
});

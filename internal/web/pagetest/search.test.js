import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { GROUP } from "../static/base/values.js";
import { searchBox } from "../static/core/route.js";
import { app, page } from "../static/core/state.js";
import { search } from "../static/search/offer.js";
import { account, button, group, mail, start, visit } from "./mails.js";
import { server } from "./setup.js";

const found = document.querySelector("#found");
const lines = () => [...found.querySelectorAll(".opt")];
const line = (text) => lines().find((one) => one.textContent.includes(text));
const parts = () => [...found.querySelectorAll(".part span:first-child")].map((part) => part.textContent);
const press = (key) => searchBox.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
const address = () => decodeURIComponent(location.hash.slice(1));
const recent = () => JSON.parse(app.state.prefs.recent ?? "[]");
const type = async (text) => {
  searchBox.focus();
  searchBox.value = text;
  searchBox.dispatchEvent(new Event("input"));
  await vi.waitFor(() => assert.equal(asked.at(-1)?.get("q"), text));
  await vi.waitFor(() => assert.equal(found.hidden, false));
};
const shop = (key, more) => group(GROUP.PATTERNS, { 1: 2 }, { key, name: "Shop " + key, pattern: "order *", ...more });
let answer = {};
let asked = [];
beforeEach(() => {
  asked = [];
  answer = { items: [], total: 0, keys: {} };
  const fetched = globalThis.fetch;
  globalThis.fetch = (path, options) => {
    if (path.startsWith("api/mails?")) asked.push(new URLSearchParams(path.split("?")[1]));
    return fetched(path, options);
  };
  server.mails = () => answer;
  server.pref = () => null;
  for (const name of ["renderList", "renderSide", "renderRead", "render", "close", "open", "visit"])
    page[name] = () => {};
  page.search = search;
  start({ accounts: [account(1, "Work")], builtins: [{ name: "Bank" }] });
  app.inside = { at: "" };
  searchBox.blur();
  searchBox.value = "";
  return () => (globalThis.fetch = fetched);
});

test("pages, groups and mails show while the user types, with the found letters marked", async () => {
  app.state.rows = [shop("a"), shop("b"), shop("c")];
  answer = { items: [mail(1, { subject: "Order from a shop" })], total: 9, keys: { b: 1, a: 2 } };
  await type("SHOP");
  assert.deepEqual(parts(), ["Groups", "Mails"]);
  assert.ok(lines()[0].textContent.includes("Shop b"), "the best group is first");
  assert.equal(line("Shop c"), undefined);
  assert.ok([...found.querySelectorAll("mark")].every((mark) => /shop/i.test(mark.textContent)));
  assert.ok(line("All mails").textContent.includes("9"));
});

test("only similar mail says that it is similar", async () => {
  answer = { near: true, items: [mail(1, { subject: "GitHub" })], total: 1, keys: {}, lit: ["github"] };
  await type("gthub");
  assert.deepEqual(parts(), ["Similar"]);
  assert.equal(found.querySelector("mark").textContent, "GitHub");
});

test("the arrow keys choose, and Enter goes to the page", async () => {
  await type("prot");
  assert.deepEqual(parts(), ["Go to"]);
  const [first] = lines();
  assert.deepEqual([first.className, first.querySelector("span.cut").textContent], ["opt one", "Protected"]);
  press("ArrowDown");
  assert.equal(searchBox.getAttribute("aria-activedescendant"), lines()[0].id);
  press("ArrowUp");
  assert.equal(lines().at(-1).getAttribute("aria-selected"), "true", "up from the first goes to the last");
  press("ArrowDown");
  press("Enter");
  assert.equal(address(), "g/2");
  assert.equal(searchBox.value, "");
  assert.equal(found.hidden, true);
});

test("Enter without a choice searches, and Escape only closes the list", async () => {
  visit("g/3");
  await type("order");
  press("Escape");
  assert.deepEqual([found.hidden, app.query, searchBox.value], [true, "", "order"]);
  press("Enter");
  assert.equal(app.query, "order");
  assert.equal(address(), "g/3", "the search starts in the open group");
  visit("rules");
  search();
  assert.equal(address(), "inbox", "rules have no mail");
});

test("the last searches come once, the newest first, and each can be removed", async () => {
  for (const text of ["jira", "order", "JIRA", "x"]) {
    searchBox.value = text;
    search();
  }
  assert.deepEqual(recent(), ["JIRA", "order"]);
  searchBox.value = "";
  searchBox.dispatchEvent(new Event("input"));
  assert.deepEqual(parts(), ["Last searches"]);
  button(line("JIRA"), "Remove").click();
  assert.deepEqual(recent(), ["order"]);
  assert.equal(lines().length, 1, "the list stays open");
  button(line("order"), "Remove").click();
  assert.equal(found.hidden, true);
});

test("an old answer never replaces a newer one", async () => {
  const waits = {};
  server.mails = () => {
    const query = asked.at(-1).get("q");
    return new Promise((done) => (waits[query] = () => done({ items: [mail(1, { subject: query })], total: 1 })));
  };
  const typed = async (text) => {
    searchBox.value = text;
    searchBox.dispatchEvent(new Event("input"));
    await vi.waitFor(() => assert.ok(waits[text]));
  };
  await typed("first");
  await typed("second");
  waits.second();
  await vi.waitFor(() => assert.ok(line("second")));
  waits.first();
  await new Promise((done) => setTimeout(done, 20));
  assert.ok(line("second"));
  assert.equal(line("first"), undefined);
});

test("after a result opens, the keys work on the list again", async () => {
  app.state.rows = [shop("a")];
  for (const [text, target] of [
    ["shop", "key/a"],
    ["bank", "g/2/Bank"],
  ]) {
    answer = text === "shop" ? { items: [mail(1)], total: 1, keys: { a: 1 } } : { items: [], total: 0 };
    await type(text);
    assert.equal(document.activeElement, searchBox);
    lines()[0].click();
    assert.equal(address(), target);
    assert.notEqual(document.activeElement, searchBox);
  }
});

test("in Spam the search looks only at spam", async () => {
  visit("g/7");
  await type("prize");
  assert.equal(asked.at(-1).get("group"), "7");
});

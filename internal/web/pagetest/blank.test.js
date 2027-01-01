// A page without mail says what it is for, and what the user can do.
import assert from "node:assert/strict";
import { beforeEach, test } from "vitest";

import { GROUP } from "../static/base/values.js";
import { insideAt, searchBox } from "../static/core/route.js";
import { app, page } from "../static/core/state.js";
import { renderList } from "../static/list/list.js";
import { log } from "../static/rules/log.js";
import { rules } from "../static/rules/rules.js";
import { account, button, start, visit } from "./mails.js";
import { server } from "./setup.js";

const list = document.querySelector("#list");
const shown = () => {
  renderList();
  return list.querySelector(".empty").textContent;
};
const place = (role) => ({ name: role, role, local: true });
beforeEach(() => {
  Object.assign(page, { renderSide() {}, renderTop() {}, renderRead() {}, renderList, render: renderList, log, rules });
  server.unsubs = () => [];
  const folders = ["sent", "drafts", "archive", "trash"].map(place);
  start({ accounts: [account(1, "Work", { folders, fromName: "Alex Doe" }), account(2, "Private", { folders })] });
  app.inside = { at: "" };
});

test("each empty page has its own text", () => {
  const texts = new Set();
  const pages = ["inbox", "unread", "starred", "sent", "drafts", "archive", "trash", "rules/yours", "log"];
  for (const address of [...pages, ...[1, 2, 3, 4, 5, 6, 7].map((number) => "g/" + number)]) {
    visit(address);
    const text = shown();
    assert.doesNotMatch(text, /blank-|\{|undefined/, address);
    texts.add(text);
  }
  assert.equal(texts.size, pages.length + 7);
});

test("an empty inbox knows the name of the user", () => {
  visit("inbox");
  assert.match(shown(), /Inbox zero\. Well done, Alex/);
  app.state.accounts[0].fromName = "";
  assert.match(shown(), /Inbox zero\. Well doneYou/);
});

test("one account offers all accounts, if there are more", () => {
  visit("g/3");
  assert.doesNotMatch(shown(), /Show all accounts/);
  app.account = 1;
  app.request = 0;
  page.visit = page.close = () => {};
  shown();
  server.mails = () => ({ items: [], total: 0 });
  button(list, "Show all accounts").click();
  assert.equal(app.account, 0);
});

test("a search without a result can go on in spam, or be cleared", () => {
  visit("inbox");
  app.query = searchBox.value = "zzqq";
  assert.match(shown(), /zzqq/);
  app.inside = { wait: true, at: insideAt() };
  shown();
  assert.equal(button(list, "Search in spam"), undefined, "the search still runs");
  app.inside = { at: "" };
  shown();
  button(list, "Search in spam").click();
  assert.equal(decodeURIComponent(location.hash), "#g/" + GROUP.SPAM);
  shown();
  assert.equal(button(list, "Search in spam"), undefined, "it is there already");
  let searches = 0;
  page.search = () => searches++;
  button(list, "Clear the search").click();
  assert.deepEqual([searchBox.value, searches], ["", 1]);
});

test("if no account ever answered, the page says why and can try again", () => {
  visit("inbox");
  const dead = { lastScan: 0, lastError: "login failed" };
  Object.assign(app.state.accounts[0], dead);
  assert.match(shown(), /Inbox zero/, "the other account works");
  Object.assign(app.state.accounts[1], dead);
  assert.match(shown(), /login failed/);
  let scans = 0;
  page.scan = () => scans++;
  button(list, "Try again").click();
  assert.equal(scans, 1);
});

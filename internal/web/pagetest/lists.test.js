import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { GROUP } from "../static/base/values.js";
import { loadMails } from "../static/core/load.js";
import { app, page } from "../static/core/state.js";
import { mailMenu, rowMenu } from "../static/frame/menus.js";
import { renderList } from "../static/list/list.js";
import { button, group, mail, start, visit } from "./mails.js";
import { server } from "./setup.js";

const list = document.querySelector("#list");
const texts = (selector) => [...list.querySelectorAll(selector)].map((node) => node.textContent);
const headers = () => texts("[role=columnheader]").filter(Boolean);
const names = () => texts(".row button > .cut > .cut:first-child");
const show = (address) => {
  visit(address);
  renderList();
};
const bank = (key, last, latest) =>
  group(GROUP.PROTECTED, { 1: 1, 2: 1 }, { key, name: key, reasons: ["Bank"], because: ["konto"], last, latest });

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "setInterval"] }); // the queue must not go to the server
  for (const name of ["close", "renderSide", "renderRead", "renderTop"]) page[name] = () => {};
  Object.assign(page, { render: renderList, renderList, rowMenu, mailMenu });
  server.pref = () => null;
  start({ builtins: [{ name: "Bank" }] });
  return () => vi.useRealTimers();
});

test("protected groups show the last mail, the newest first, and the reason as a tip", () => {
  app.state.rows = [bank("Old bank", "Old mail", 100), bank("New bank", "New mail", 200)];
  show("g/2");
  assert.ok(headers().includes("Last mail") && !headers().includes("Reason"), headers().join());
  assert.deepEqual(texts(".row .pat"), ["New mail", "Old mail"]);
  assert.equal(list.querySelector("[aria-sort=descending]").textContent, "Latest");
  assert.match(list.querySelector(".row .pat").title, /konto/);
});

test("a click on a header sorts the list, and a second click turns it around", () => {
  app.state.rows = [bank("B", "1", 1), bank("A", "2", 2), bank("C", "3", 3)];
  show("g/2");
  button(list, "Sender").click();
  assert.deepEqual(names(), ["A", "B", "C"]);
  button(list, "Sender").click();
  assert.deepEqual(names(), ["C", "B", "A"]);
});

test("patterns show the pattern and not the last mail", () => {
  app.state.rows = [group(GROUP.PATTERNS, { 1: 2 }, { pattern: "order sent", last: "Order 5 sent" })];
  show("g/3");
  assert.ok(headers().includes("Pattern") && !headers().includes("Last mail"));
  assert.deepEqual(texts(".row .pat"), ["order sent"]);
});

test("the last mail is of the chosen account", () => {
  const part = (last, latest) => ({ last, latest, examples: [], folder: "", locked: 0 });
  const parts = { 1: part("New one", 200), 2: part("Old one", 100) };
  app.state.rows = [group(GROUP.PEOPLE, { 1: 3, 2: 2 }, { last: "New one", latest: 200, parts })];
  for (const [account, last, size] of [
    [0, "New one", "5"],
    [1, "New one", "3"],
    [2, "Old one", "2"],
  ]) {
    app.account = account;
    show("g/6");
    assert.deepEqual([...texts(".row .pat"), ...texts(".row .at-side")], [last, size]);
  }
});

test("all spam can go to the trash together", () => {
  app.state.rows = ["a", "b"].map((key) => group(GROUP.SPAM, { 1: 2 }, { key, name: key }));
  show("g/7");
  list.querySelector(".th .tick").click();
  assert.match(list.querySelector("h1").textContent, /2 selected/);
  button(list.querySelector(".bar"), "Delete").click();
  assert.deepEqual(
    app.queue.map(({ step }) => [step.key, step.action, step.seen]),
    [
      ["a", "trash", 2],
      ["b", "trash", 2],
    ],
  );
  assert.equal(texts(".row").length, 0, "the rows leave at once");
});

test("the box for all mails is in the table header", () => {
  app.mails = { items: [mail(1), mail(2), mail(3)], total: 3 };
  show("inbox");
  const all = () => list.querySelector(".th .tick");
  assert.equal(list.querySelector(".bar .tick"), null);
  list.querySelector(".row .tick").click();
  assert.deepEqual([all().checked, all().indeterminate], [false, true]);
  all().click();
  assert.equal(list.querySelectorAll(".row.sel").length, 0, "with a part selected, a click clears it");
  all().click();
  assert.equal(list.querySelectorAll(".row.sel").length, 3);
  assert.equal(all().checked, true);
});

test("a search shows groups and mails", () => {
  const rows = ["a", "b", "c"].map((key) => group(GROUP.PATTERNS, { 1: 1 }, { key, name: key, pattern: "x" }));
  app.state.rows = rows;
  app.query = "x";
  app.mails = { items: [mail(1), mail(2)], total: 2, keys: { b: 0, a: 1 } };
  show("g/3");
  assert.deepEqual(names(), ["b", "a"], "the best group is first, and only groups with a hit show");
  assert.deepEqual(texts(".choice .num"), ["2", "2"]);
  list.querySelector('[data-value="mails"]').click();
  assert.equal(texts(".row.mail").length, 2);
  list.querySelector('[data-value="groups"]').click();
  assert.equal(texts(".row.group").length, 2);
});

// The text of a mail comes later, from the mail server.
for (const near of [false, true])
  test(`a mail with the word in its text is ${near ? "above similar" : "below exact"} results`, async () => {
    const keys = ["a", "b", "c", "d"];
    app.state.rows = keys.map((key) => group(GROUP.PATTERNS, { 1: 1 }, { key, name: key, pattern: "x" }));
    const inText = [mail(3, { key: "c" }), mail(1, { key: "a" }), mail(4, { key: "d" })];
    server.mails = () => ({
      items: [mail(1, { key: "a" }), mail(2, { key: "b" })],
      total: 2,
      keys: { a: 1, b: 2 },
      near,
    });
    server.inside = () => ({ items: inText });
    app.query = "order";
    app.inside = { at: "" };
    visit("g/3");
    await loadMails();
    await vi.waitFor(() => assert.equal(app.mails.total, 4));
    renderList();
    assert.equal(names().join(""), near ? "cdab" : "abcd");
    list.querySelector('[data-value="mails"]').click();
    assert.deepEqual(
      texts(".row .subj")
        .map((text) => text.slice(-1))
        .join(""),
      near ? "3412" : "1234",
    );
  });

test("Back goes to the list that opened the group, or to its own group", () => {
  app.state.rows = [bank("a", "x", 1)];
  const back = () => {
    show("key/a");
    button(list, "Back").click();
    return decodeURIComponent(location.hash.slice(1));
  };
  assert.equal(back(), "g/2/Bank");
  app.cameFrom = "inbox";
  assert.equal(back(), "inbox");
});

test("the page of a protected group shows only its own rows", () => {
  app.state.rows = [bank("a", "x", 1), group(GROUP.PROTECTED, { 1: 1 }, { key: "b", reasons: ["Work"] })];
  show("g/2/Bank");
  assert.equal(texts(".row").length, 1);
  assert.match(list.querySelector("h1").textContent, /Bank/);
});

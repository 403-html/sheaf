// "Set up" makes the folders at the providers fit the groups. It moves much mail, so it asks well.
import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { toastBox } from "../static/base/ui.js";
import { page } from "../static/core/state.js";
import { shelveAll } from "../static/rules/shelve.js";
import { account, builtin, button, start } from "./mails.js";
import { server } from "./setup.js";

const box = () => document.querySelector("dialog.box");
const own = (name) => ({ name, role: "", local: true });
const place = (number, name, places) => ({ account: number, group: name, places });
const names = () => [...box().querySelectorAll(".shelf .field")];
const sure = () => box().querySelectorAll(".sure input")[1];
const tidy = () => box().querySelectorAll(".sure input")[0];
const set = (field, value) => {
  if (field.type === "checkbox") field.checked = value;
  else field.value = value;
  field.dispatchEvent(new Event(field.type === "checkbox" ? "change" : "input", { bubbles: true }));
};
const doIt = () => button(box(), "Do it");
let places = [];
let posts = [];
let result = {};
const open = async () => {
  shelveAll();
  await vi.waitFor(() => assert.ok(box()));
};
beforeEach(() => {
  posts = [];
  places = [
    place(1, "Bank", { INBOX: 5 }),
    place(2, "Bank", { INBOX: 1, Bank: 2 }),
    place(1, "sent", { INBOX: 1 }),
    place(1, "", { Old: 3, INBOX: 9 }),
  ];
  result = { filed: 10, folders: 1, errors: [] };
  for (const name of ["render", "renderTop", "renderSide", "renderList", "renderRead"]) page[name] = () => {};
  page.refresh = async () => {};
  server.progress = () => "Work: moving 3 of 9";
  server.shelve = (request) => {
    if (!request) return places;
    posts.push(request);
    return result;
  };
  start({
    builtins: [builtin("Bank"), builtin("Security")],
    accounts: [account(1, "Work", { folders: [own("Old")] }), account(2, "Home", { folders: [own("Bank")] })],
  });
  toastBox.hidden = true;
});

test("Cancel has the focus, Enter cancels, and nothing moves", async () => {
  await open();
  assert.equal(document.activeElement.textContent, "Cancel");
  box().querySelector("form").requestSubmit();
  assert.equal(box(), null);
  assert.deepEqual(posts, []);
});

test("the window counts what moves, and starts only after the check mark", async () => {
  await open();
  assert.match(box().textContent, /In every account: Work, Home/);
  assert.match(box().textContent, /New folders: 1, mails to move: 10/, "the folder Bank is there in one account");
  assert.match(box().textContent, /tries to delete: Old/);
  assert.equal(doIt().disabled, true);
  set(sure(), true);
  assert.equal(doIt().disabled, false);
  set(tidy(), false);
  assert.match(box().textContent, /mails to move: 7/, "mail of old folders stays");
  assert.doesNotMatch(box().textContent, /tries to delete/);
  const [bank, sent] = names();
  assert.equal(sent.disabled, true, "the folder for sent mail has its name from the provider");
  for (const wrong of ["", "Money/Bank"]) {
    set(bank, wrong);
    assert.equal(doIt().disabled, true, wrong);
  }
  set(bank, "Money");
  assert.match(box().textContent, /New folders: 2, mails to move: 9/);
  assert.equal(doIt().disabled, false);
  button(box(), "Cancel").click();
});

test("the work blocks the page, and then says what it did", async () => {
  let finish = null;
  server.shelve = (request) => {
    if (!request) return places;
    posts.push(request);
    return new Promise((done) => (finish = () => done({ ...result, kept: ["Old"] })));
  };
  const all = shelveAll();
  await vi.waitFor(() => assert.ok(box()));
  set(box().querySelectorAll(".shelf .tick")[1], false);
  set(sure(), true);
  doIt().click();
  await vi.waitFor(() => assert.ok(finish));
  box().close();
  assert.ok(box().open, "Escape does not close it");
  finish();
  await vi.waitFor(() => assert.match(box().textContent, /Done\. Mails moved: 10\. Old folders deleted: 1/));
  assert.match(box().textContent, /stay empty: Old/);
  assert.match(box().textContent, /Check the filters/);
  button(box(), "OK").click();
  await all;
  assert.equal(box(), null);
  const groups = [1, 2].map((number) => ({ Account: number, Group: "Bank", Folder: "Bank" }));
  assert.deepEqual(posts, [{ Tidy: true, Groups: groups }]);
});

test("a stop in the middle says why, and that it can go on", async () => {
  result.errors = ["Work: no answer"];
  await open();
  set(sure(), true);
  doIt().click();
  await vi.waitFor(() => assert.match(box().textContent, /Work: no answer.*You can start it again/));
  button(box(), "OK").click();
});

test("if all is in place, there is nothing to start", async () => {
  places = [place(2, "Bank", { Bank: 2 })];
  shelveAll();
  await vi.waitFor(() => assert.match(box().textContent, /Everything is already in place/));
  button(box(), "OK").click();
  assert.deepEqual(posts, []);
  places = [place(1, "", { INBOX: 2 })];
  await shelveAll();
  assert.match(toastBox.textContent, /No protected group has mail/);
  server.shelve = () => {
    throw new Error("no connection");
  };
  await shelveAll();
  assert.equal(toastBox.className, "bad");
  assert.equal(box(), null);
});

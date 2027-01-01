import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { toastBox } from "../static/base/ui.js";
import { GROUP } from "../static/base/values.js";
import { searchBox } from "../static/core/route.js";
import { app, page, selected } from "../static/core/state.js";
import { mailMenu, rowMenu, viewMenu } from "../static/frame/menus.js";
import { account, group, mail, start, visit } from "./mails.js";
import { server } from "./setup.js";

const texts = (items) => items.map((item) => item.text);
const run = (items, text) => items.find((item) => item.text === text).run();
beforeEach(() => {
  for (const name of ["renderList", "renderSide", "renderRead", "render", "renderTop", "close"]) page[name] = () => {};
  page.refresh = async () => {};
  server.pref = () => null;
  const own = { fromAddr: "me@work.example", username: "me@work.example" };
  start({ accounts: [account(1, "Work", own)], builtins: [{ name: "Bank" }] });
  visit("inbox");
});

test("a mail can be opened, answered, moved and searched by its sender", () => {
  const items = mailMenu(mail(1));
  for (const text of ["Open", "Reply", "Archive", "Spam", "Write new mail", "Find mail from this address", "Delete"])
    assert.ok(texts(items).includes(text), text);
  assert.ok(!texts(items).includes("Send similar"), "only my own mail has it");
  assert.ok(texts(mailMenu(mail(2, { addr: "me@work.example" }))).includes("Send similar"));
});

test("a search for the sender shows the groups first", () => {
  let mode = "";
  page.search = (value) => (mode = value);
  run(mailMenu(mail(1)), "Find mail from this address");
  assert.deepEqual([searchBox.value, mode], ["anna@y.example", "groups"]);
});

test("a new mail to the sender comes from the account that got the mail", () => {
  let draft = null;
  page.write = (value) => (draft = value);
  run(rowMenu(group(GROUP.PEOPLE, { 2: 1 }, { sender: "anna@y.example" })), "Write new mail");
  assert.deepEqual(draft, { account: 2, to: "anna@y.example" });
});

test("a selected mail has the menu of the whole selection, another mail has its own", () => {
  app.mails.items = [mail(1), mail(2), mail(3)];
  selected.add(1).add(2);
  const many = texts(mailMenu(app.mails.items[0]));
  assert.ok(many.includes("Archive") && !many.includes("Open"), many.join());
  assert.ok(texts(mailMenu(app.mails.items[2])).includes("Open"));
});

// Nobody should answer a dangerous mail, or keep it in the archive.
test("a suspicious mail has no answer and no archive", () => {
  const sender = { sender: "bank@fake.example" };
  for (const items of [
    mailMenu(mail(1, { group: GROUP.SUSPICIOUS })),
    rowMenu(group(GROUP.SUSPICIOUS, { 1: 1 }, sender)),
  ]) {
    assert.ok(!texts(items).some((text) => /reply|write|archive/i.test(text)), texts(items).join());
    assert.ok(texts(items).includes("Copy address"));
    assert.ok(texts(items).includes("Delete"));
  }
});

test("spam can only go back or to the trash", () => {
  const items = texts(mailMenu(mail(1, { group: GROUP.SPAM })));
  assert.ok(items.includes("Not spam") && items.includes("Delete"));
  assert.ok(!items.some((text) => /archive|star|unread/i.test(text)), items.join());
});

test("the address goes to the clipboard, or into the message if that fails", async () => {
  const write = vi.spyOn(navigator.clipboard, "writeText");
  const said = () => toastBox.querySelector(".said")?.textContent;
  write.mockResolvedValueOnce();
  run(mailMenu(mail(1)), "Copy address");
  assert.deepEqual(write.mock.calls, [["anna@y.example"]]);
  await vi.waitFor(() => assert.match(said(), /copied/));
  write.mockRejectedValueOnce(new Error("no"));
  run(mailMenu(mail(1)), "Copy address");
  await vi.waitFor(() => assert.equal(said(), "anna@y.example"));
  write.mockRestore();
});

test("a line of the left menu can mark its mail as read, if some is unread", async () => {
  assert.deepEqual(viewMenu("g/6"), []);
  app.state.rows = [group(GROUP.PEOPLE, { 1: 2 }, { unread: { 1: 1 } })];
  let view = null;
  server["read/all"] = (request) => {
    view = request;
    return [];
  };
  assert.deepEqual(texts(viewMenu("g/6")), ["Mark all as read"]);
  viewMenu("g/6")[0].run();
  await vi.waitFor(() => assert.deepEqual(view, { Account: 0, Group: 6 }));
  assert.deepEqual(viewMenu("f/1/Shops"), []);
  assert.deepEqual(texts(viewMenu("g/2")), ["New group"]);
});

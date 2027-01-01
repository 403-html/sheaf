import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { GROUP } from "../static/base/values.js";
import { app, page } from "../static/core/state.js";
import { renderSide } from "../static/frame/side.js";
import { renderMe } from "../static/frame/status.js";
import { factsView } from "../static/reader/mailhead.js";
import { account, group, mail, start } from "./mails.js";
import { server } from "./setup.js";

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

test("the account menu has the same numbers as Whole inbox", () => {
  let size = null;
  page.renderMe = (sizeOf) => (size = sizeOf);
  app.state.rows.push(group(GROUP.SPAM, { 1: 7 }, {}), group(GROUP.PEOPLE, { 2: 3 }, {}));
  const inbox = () => draw('a[href="#inbox"] .num')[0];
  assert.equal(inbox(), "17", "spam does not count");
  assert.deepEqual([size(0), size(1), size(2)], ["17", "9", "8"]);
  app.account = 2;
  assert.equal(inbox(), "8");
});

test("an open mail says its protected group and how many mails are there", () => {
  const [row] = app.state.rows;
  const facts = factsView(mail(1, { key: row.key, group: GROUP.PROTECTED }), row);
  assert.equal(facts.querySelector("button").textContent, "Bank14");
  facts.querySelector("button").click();
  assert.equal(decodeURIComponent(location.hash), "#key/" + row.key);
});

test("the folders of the providers stay open or closed, as the user left them", () => {
  const saved = [];
  server.pref = ({ Name, Value }) => void saved.push([Name, Value]);
  const own = (name) => ({ name, role: "", local: true });
  app.state.accounts = [
    account(1, "Work", { folders: [own("Shops")] }),
    account(2, "Home", { folders: [own("Trips")] }),
  ];
  app.state.prefs.look = JSON.stringify({ off: [] });
  const folders = () => {
    renderSide();
    return document.querySelector("#side .folders-all");
  };
  assert.equal(folders().open, false);
  folders().querySelector("summary").click();
  assert.equal(folders().open, true);
  folders().querySelector("summary").click();
  assert.equal(folders().open, false);
  location.hash = "#" + encodeURIComponent("f/1/Shops");
  assert.equal(folders().open, true, "the open folder is always in sight");
  app.account = 2;
  assert.doesNotMatch(folders().textContent, /Shops/);
  assert.deepEqual(saved, [
    ["folders", "1"],
    ["folders", ""],
  ]);
});

test("another account in the menu changes the page", async () => {
  Object.assign(page, { renderMe, showPage: () => {}, render: renderSide, close: () => {}, loadMails: async () => {} });
  server.mails = () => ({ items: [], total: 0 });
  renderSide();
  document.querySelector("#me .who").click();
  [...document.querySelectorAll("[role=option]")].find((one) => one.textContent.startsWith("PPrivate")).click();
  assert.equal(app.account, 2);
  await vi.waitFor(() => assert.match(document.querySelector("#me .who").textContent, /Private/));
});

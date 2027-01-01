// Clicks on mail wait for a moment, leave the page at once, and go to the server together.
import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { toastBox } from "../static/base/ui.js";
import { GROUP } from "../static/base/values.js";
import { archive, decide, rowTools, trash } from "../static/core/decide.js";
import { loadMails, refresh, showPage } from "../static/core/load.js";
import { flag } from "../static/core/marks.js";
import { moveTo } from "../static/core/move.js";
import { catchUp, drain, enqueue, loadState, wait, working } from "../static/core/queue.js";
import { run, undo } from "../static/core/run.js";
import { app, page } from "../static/core/state.js";
import { renderSide } from "../static/frame/side.js";
import { renderList } from "../static/list/list.js";
import { account, button, group, mail, start, usual, visit } from "./mails.js";
import { server } from "./setup.js";

const QUIET = 2600; // milliseconds without a click, then the clicks go out
const list = document.querySelector("#list");
const pass = (time = 0) => vi.advanceTimersByTimeAsync(time);
const rows = () => [...list.querySelectorAll(".row")].map((row) => row.textContent);
const said = () => toastBox.querySelector(".said").textContent;
const number = (address) =>
  Number(document.querySelector(`#side a[href="#${encodeURIComponent(address)}"] .num`)?.textContent ?? 0);
let calls = []; // the steps of each request
let box = {}; // what the server has
let answer = (step) => step;
const shop = (key, more) =>
  group(GROUP.PATTERNS, { 1: 2 }, { key, name: key, sender: `${key}@shop.example`, pattern: "order *", ...more });
beforeEach(async () => {
  vi.useFakeTimers();
  calls = [];
  box = { rows: [], mails: [], batches: [] };
  answer = () => ({ errors: [], archived: 1 });
  start();
  app.state = null;
  Object.assign(app, { request: 0, inside: { at: "" }, current: null, compose: null });
  const state = () =>
    structuredClone(
      usual({
        accounts: [account(1, "Work")],
        builtins: [{ name: "Bank" }, { name: "HR" }],
        rows: box.rows,
        batches: box.batches,
      }),
    );
  server.state = state;
  server.mails = () => structuredClone({ items: box.mails, total: box.mails.length, keys: {} });
  server.pref = () => null;
  server.batch = ({ steps }) => {
    calls.push(steps);
    box.batches = [{ id: box.batches.length + 1 }, ...box.batches];
    return steps.map(answer);
  };
  Object.assign(page, {
    renderMe() {},
    renderTop() {},
    renderRead() {},
    visit() {},
    close() {},
    async applyLang() {},
    renderSide,
    renderList,
    loadState,
    loadMails,
    refresh,
    showPage,
    undo,
    render() {
      renderSide();
      renderList();
    },
  });
  return async () => {
    app.queue = [];
    await vi.runOnlyPendingTimersAsync();
    vi.useRealTimers();
  };
});
const open = async (address, content) => {
  Object.assign(box, content);
  visit(address);
  await refresh();
};

test("mails leave at once, and one request takes them all after the last click", async () => {
  await open("inbox", { mails: [mail(1), mail(2), mail(3), mail(4)] });
  archive([1]);
  await pass(1500);
  archive([2]);
  trash([3]);
  assert.equal(rows().length, 1);
  assert.match(said(), /3 mails wait/);
  await pass(1500);
  assert.equal(calls.length, 0, "each click starts the time again");
  box.mails = [mail(4)];
  await pass(QUIET);
  assert.deepEqual(calls, [
    [
      { do: "archive", ids: [1, 2] },
      { do: "delete", ids: [3] },
    ],
  ]);
});

test("without a pause, the clicks go out after 15 seconds", async () => {
  await open("inbox", { mails: Array.from({ length: 20 }, (_, i) => mail(i + 1)) });
  for (let i = 1; i <= 16; i++) {
    archive([i]);
    await pass(1000);
  }
  assert.equal(calls.length, 1);
});

test("Undo before the time is over changes nothing on the server", async () => {
  await open("inbox", { mails: [mail(1), mail(2)] });
  const before = rows().length;
  archive([1]);
  button(toastBox, "Undo").click();
  await pass(QUIET);
  assert.equal(rows().length, before);
  assert.equal(said(), "Nothing changed");
  assert.deepEqual(calls, []);
});

test("clicks during a slow request wait for the next one, and Undo takes back both", async () => {
  await open("inbox", { mails: [mail(1), mail(2), mail(3)] });
  const finish = [];
  const { batch } = server;
  server.batch = async (request) => {
    await new Promise((done) => finish.push(done));
    return batch(request);
  };
  archive([1]);
  await pass(QUIET);
  assert.equal(working, true);
  archive([2]);
  await pass(QUIET);
  assert.equal(finish.length, 1, "only one request at a time");
  box.mails = [mail(2), mail(3)];
  finish.shift()();
  await pass();
  assert.ok(!rows().some((row) => row.includes("Mail 2")), "the second mail stays away");
  await pass(QUIET);
  box.mails = [mail(3)];
  finish.shift()();
  await pass();
  assert.deepEqual(
    calls.map(([step]) => step.ids),
    [[1], [2]],
  );
  assert.match(said(), /2 archived/, "one message for both");
  server.batch = ({ steps }) => {
    calls.push(steps);
    return steps.map(() => ({ restored: 1, missing: 0, errors: [] }));
  };
  button(toastBox, "Undo").click();
  await pass();
  assert.deepEqual(calls.at(-1), [
    { do: "undo", id: 1 },
    { do: "undo", id: 2 },
  ]);
  assert.match(said(), /2 put back/);
});

test("a failed request brings the mails back and says why", async () => {
  await open("inbox", { mails: [mail(1), mail(2)] });
  const before = rows().length;
  server.batch = () => {
    throw new Error("no connection");
  };
  archive([1]);
  await pass(QUIET);
  assert.equal(rows().length, before);
  assert.equal(toastBox.className, "bad");
  assert.equal(working, false);
});

test("a group moves to its new place at once, and all numbers fit", async () => {
  await open("g/3", { rows: [shop("a"), shop("b"), shop("c")] });
  assert.deepEqual([number("inbox"), number("g/3"), number("g/2/Bank")], [6, 6, 0]);
  moveTo("Bank", "a@shop.example", "order *", app.state.rows[0]);
  moveTo("HR", "b@shop.example", "order *", app.state.rows[1]);
  assert.deepEqual([number("inbox"), number("g/3"), number("g/2/Bank"), number("g/2/HR")], [6, 2, 2, 2]);
  decide(app.state.rows[0], "once", null);
  assert.equal(app.queue.length, 2, "a row that moves has no other action");
  decide(app.state.rows[2], "once", null);
  assert.equal(number("g/3"), 0);
  await pass(QUIET);
  assert.deepEqual(
    calls.map((steps) => steps.map((step) => step.to ?? step.action)),
    [["Bank", "HR", "once"]],
  );
  assert.match(said(), /archived.*2 senders/);
});

test("Not a person leaves People at once", async () => {
  await open("g/6", { rows: [group(GROUP.PEOPLE, { 1: 1 }, { key: "p", sender: "bot@y.example" })] });
  decide(app.state.rows[0], "automated", null);
  assert.equal(app.state.rows[0].group, GROUP.SINGLE);
  assert.equal(number("g/6"), 0);
  await pass(QUIET);
  assert.equal(calls[0][0].action, "automated");
});

test("after a move, the open group stays open under its new key", async () => {
  const row = shop("a", { key: "3-a" });
  await open("key/3-a", { rows: [row], mails: [mail(1, { key: "3-a" })] });
  moveTo("Bank", row.sender, row.pattern, app.state.rows[0]);
  box.rows = [{ ...row, key: "2-a", group: GROUP.PROTECTED, reasons: ["Bank"] }];
  box.mails = [mail(1, { key: "2-a" })];
  await pass(QUIET);
  assert.equal(decodeURIComponent(location.hash), "#key/2-a");
  assert.ok(rows().some((text) => text.includes("Mail 1")));
});

test("another action sends the waiting clicks first", async () => {
  await open("inbox", { mails: [mail(1)] });
  const order = [];
  const { batch } = server;
  server.batch = (request) => {
    order.push("batch");
    return batch(request);
  };
  server["rule/edit"] = () => {
    order.push("rule");
    return {};
  };
  archive([1]);
  const done = run("rule/edit", {}, () => "");
  await pass();
  await done;
  assert.deepEqual(order, ["batch", "rule"]);
});

test("buttons that need the mail server are off while the queue works", async () => {
  await open("inbox", { mails: [mail(1)] });
  const scan = wait(document.createElement("button"));
  const shut = wait(Object.assign(document.createElement("button"), { disabled: true }));
  list.after(scan, shut);
  let finish = null;
  server.batch = () => new Promise((done) => (finish = () => done([{ errors: [], archived: 1 }])));
  archive([1]);
  await pass(QUIET);
  assert.equal(scan.disabled, true);
  assert.equal(wait(document.createElement("button")).disabled, true, "also a new one");
  finish();
  await pass();
  assert.deepEqual([scan.disabled, shut.disabled], [false, true]);
  scan.remove();
  shut.remove();
});

test("more than 500 steps go in parts", async () => {
  await open("inbox", {});
  for (let i = 0; i < 501; i++) enqueue({ do: "forget", forget: { rule: i } }, { rule: "r" + i });
  await drain();
  assert.deepEqual(
    calls.map((steps) => steps.length),
    [500, 1],
  );
  assert.match(said(), /501 rules removed/);
});

test("after a reload, the page waits for the clicks that the server still has", async () => {
  await open("inbox", { mails: [mail(1)] });
  let left = 2;
  server.queued = () => left;
  await catchUp();
  assert.equal(working, true);
  archive([1]);
  await pass(QUIET);
  assert.deepEqual(calls, [], "new clicks wait");
  left = 0;
  await pass(QUIET);
  assert.equal(calls.length, 1);
  assert.equal(working, false);
});

test("a star stays during a fast change of the page, before the server has it", async () => {
  await open("inbox", { mails: [mail(1)], rows: [group(GROUP.PEOPLE, { 1: 1 }, { key: "a" })] });
  const sent = [];
  server.flag = (change) => void sent.push(change);
  flag([1], false, true);
  visit("g/5");
  await showPage();
  assert.equal(app.mails.items[0].flagged, true);
  assert.equal(number("starred"), 1);
  await pass(QUIET);
  assert.deepEqual(sent, [{ IDs: [1], Seen: false, On: true }]);
});

test("quick groups take the place of Change group, and one click moves the row", async () => {
  const names = (row) => rowTools(row).map((tool) => tool.getAttribute("aria-label"));
  await open("g/3", { rows: [shop("a"), group(GROUP.PROTECTED, { 1: 1 }, { key: "b", reasons: ["Bank"] })] });
  const [before] = names(app.state.rows[0]);
  assert.equal(before, "Change group");
  app.state.prefs.look = JSON.stringify({ quick: true });
  const [row, own] = app.state.rows;
  assert.deepEqual(names(row).slice(0, 2), ["Bank", "Work"]);
  assert.ok(!names(row).includes("Change group"));
  assert.ok(
    rowTools(row, true).some((tool) => tool.getAttribute("aria-label") === "Change group"),
    "the menu keeps it",
  );
  assert.equal(rowTools(own)[0].disabled, true, "it is in this group already");
  assert.ok(!names({ ...row, group: GROUP.SPAM }).includes("Bank"));
  rowTools(row)[0].click();
  assert.equal(number("g/2/Bank"), 3);
});

// The page "Unsubscribe" shows senders. Their mails are not on the page, and spam has negative numbers.
const sender = (name, more) => {
  const last = mail(1, { subject: `From ${name}` });
  const unsub = { method: "post", host: "shop.example", risky: false };
  return { id: 1, name, sender: `${name}@shop.example`, unsub, mail: last, mails: {}, inbox: {}, spam: {}, ...more };
};
const press = (name, label) =>
  [...list.querySelectorAll(".row")]
    .find((row) => row.textContent.includes(name))
    .querySelector(`[aria-label="${label}"]`)
    .click();
const DELETE = "Delete all from this sender";
const ARCHIVE = "Archive all from this sender";

test("a sender to unsubscribe leaves at once, and the message counts its mails", async () => {
  server.unsubs = () => [
    sender("prize", { spam: { 1: 3 }, ids: { 1: [-5, -6, -7] } }),
    sender("shop", { inbox: { 1: 1 }, ids: { 1: [8] } }),
  ];
  await open("unsub");
  assert.equal(rows().length, 2);
  press("prize", DELETE);
  assert.match(said(), /^3 mails wait/);
  assert.equal(rows().length, 1);
  assert.match(rows()[0], /shop/);
  await pass(QUIET);
  assert.deepEqual(calls, [[{ do: "delete", ids: [-5, -6, -7] }]]);
});

test("a sender with protected mail or spam stays with the rest, and a mail goes only once", async () => {
  server.unsubs = () => [sender("shop", { inbox: { 1: 3 }, spam: { 1: 2 }, ids: { 1: [8, 9, -4, -5] } })];
  await open("unsub");
  press("shop", ARCHIVE);
  assert.match(said(), /^2 mails wait/);
  assert.equal(list.querySelector(".row .num.big").textContent, "3", "one protected mail and the spam");
  press("shop", DELETE);
  await pass(QUIET);
  assert.deepEqual(calls, [
    [
      { do: "archive", ids: [8, 9] },
      { do: "delete", ids: [-4, -5] },
    ],
  ]);
});

test("one chosen account deletes only its own mails of a sender", async () => {
  server.unsubs = () => [sender("shop", { inbox: { 1: 1, 2: 2 }, ids: { 1: [8], 2: [9, 10] } })];
  await open("unsub");
  app.account = 2;
  renderList();
  press("shop", DELETE);
  assert.match(said(), /^2 mails wait/);
  assert.equal(rows().length, 0);
  app.account = 1;
  renderList();
  assert.equal(rows().length, 1, "the other account still has its mail");
});

test("a group that waits does not change the senders to unsubscribe", async () => {
  server.unsubs = () => [sender("shop", { inbox: { 1: 2 }, ids: { 1: [8, 9] } })];
  await open("g/2", { rows: [shop("a")] });
  decide(app.state.rows[0], "once");
  await open("unsub");
  assert.equal(list.querySelector(".row .num.big").textContent, "2");
});

import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { app, page } from "../static/core/state.js";
import { has, leaveCompose, saveDraft, send, showSave, write } from "../static/compose/compose.js";
import { composeView } from "../static/compose/composeview.js";
import { addFiles } from "../static/compose/editor.js";
import { renderTop } from "../static/frame/side.js";
import { renderRead } from "../static/reader/reader.js";
import { account, button, start } from "./mails.js";
import { server } from "./setup.js";

const pane = document.querySelector("#draft");
const form = () => pane.querySelector("form.compose");
const box = () => document.querySelector("dialog.box");
const keep = () => pane.querySelector(".keep");
const toast = () => document.querySelector("#toast .said").textContent;
const kind = () => document.querySelector("#toast").className;
const type = (name, text) => {
  const field = form().elements[name];
  field.value = text;
  field.dispatchEvent(new Event("input", { bubbles: true }));
};
const gate = () => {
  let open = null;
  const wait = new Promise((done) => (open = done));
  return { wait, open };
};
const choose = async (text) => {
  await vi.waitFor(() => assert.ok(box()));
  button(box(), text).click();
};
let saved = [];
beforeEach(() => {
  saved = [];
  for (const name of ["renderSide", "renderList", "refresh", "render"]) page[name] = () => {};
  Object.assign(page, { renderRead, renderTop, composeView, showSave, leaveCompose });
  server.contacts = () => [];
  server["draft/save"] = (request) => {
    saved.push(JSON.parse(request.get("mail")));
    return { draft: 70 + saved.length, note: "" };
  };
  start({
    accounts: [
      account(1, "Work", { fromAddr: "me@work.example" }),
      account(2, "Home", { fromAddr: "me@home.example" }),
    ],
  });
  Object.assign(app, { current: null, maker: null, outgoing: 0 });
  pane.replaceChildren();
  renderTop();
});

test("an empty mail closes without a question", async () => {
  await write();
  type("text", "  ");
  button(pane, "Close").click();
  await vi.waitFor(() => assert.equal(app.compose, null));
  assert.equal(box(), null);
  assert.equal(form(), null);
});

test("a mail with text asks, names the account, and Save has the focus", async () => {
  await write();
  type("text", "Hello");
  button(pane, "Close").click();
  await vi.waitFor(() => assert.ok(box()));
  assert.match(box().textContent, /drafts of me@work\.example/);
  assert.equal(document.activeElement.textContent, "Save draft");
  await choose("Keep writing");
  assert.equal(form().elements.text.value, "Hello");
  assert.deepEqual(saved, []);
});

test("Save keeps the draft, and Do not save leaves the server alone", async () => {
  await write({ to: "ola@x.example" });
  type("text", "Hello");
  const left = leaveCompose();
  await choose("Save draft");
  assert.equal(await left, true);
  assert.deepEqual([saved[0].to, saved[0].text, saved[0].account], ["ola@x.example", "Hello", 1]);
  await write();
  type("text", "Bye");
  const again = leaveCompose();
  await choose("Do not save");
  assert.equal(await again, true);
  assert.equal(saved.length, 1);
});

test("a failed save says why and keeps the text", async () => {
  server["draft/save"] = () => {
    throw new Error("no connection");
  };
  await write();
  type("text", "Hello");
  const left = leaveCompose();
  await choose("Save draft");
  await vi.waitFor(() => assert.ok(box()?.querySelector(".alarm")));
  assert.equal(form().elements.text.value, "Hello");
  assert.equal(form().inert, false);
  await choose("Keep writing");
  assert.equal(await left, false);
  assert.ok(app.compose);
});

test("the button saves only changes, and each save replaces the one before", async () => {
  await write();
  assert.equal(keep().disabled, true);
  type("text", "One");
  assert.equal(keep().disabled, false);
  await saveDraft();
  assert.equal(keep().disabled, true);
  assert.equal(pane.querySelector(".writer").disabled, true, "the draft stays in its account");
  assert.match(pane.querySelector(".saved").textContent, /\d/);
  type("text", "Two");
  await saveDraft();
  await saveDraft();
  assert.deepEqual(
    saved.map(({ draft, text }) => [draft, text]),
    [
      [0, "One"],
      [71, "Two"],
    ],
  );
});

test("text typed during a slow save is a new change, and closing waits for the save", async () => {
  const { wait, open } = gate();
  server["draft/save"] = async (request) => {
    saved.push(JSON.parse(request.get("mail")));
    await wait;
    return { draft: 71, note: "" };
  };
  await write();
  type("text", "One");
  const saving = saveDraft();
  type("text", "One two");
  const left = leaveCompose();
  assert.equal(box(), null, "no question during the save");
  open();
  await saving;
  await choose("Save draft");
  assert.equal(await left, true);
  assert.deepEqual(
    saved.map(({ draft, text }) => [draft, text]),
    [
      [0, "One"],
      [71, "One two"],
    ],
  );
});

test("files go to the server one time, and a removed file is a change", async () => {
  await write({ files: ["a.txt", "b.txt"].map((name) => ({ name, size: 3, file: new File(["aaa"], name) })) });
  type("subject", "Trip");
  await saveDraft();
  assert.deepEqual(
    app.compose.files.map(({ name, keep: place, file }) => [name, place, file]),
    [
      ["a.txt", 0, undefined],
      ["b.txt", 1, undefined],
    ],
  );
  pane.querySelector(".attached button").click();
  assert.equal(keep().disabled, false);
  await saveDraft();
  assert.deepEqual(saved[1].keep, [1]);
});

test("files that are too big together stay out", async () => {
  await write();
  const big = (name) => Object.defineProperty(new File([], name), "size", { value: 11 * 1024 * 1024 });
  addFiles([big("a.bin")]);
  addFiles([big("b.bin")]);
  assert.match(toast(), /too big/);
  assert.equal(pane.querySelectorAll(".attached .file").length, 1);
});

// A server without the number of the new draft: a second save would make a copy.
test("without the number of the draft, the editor closes, but never with new text", async () => {
  server["draft/save"] = () => ({ draft: 0, note: "" });
  await write();
  type("text", "One");
  await saveDraft();
  assert.equal(app.compose, null);
  await write();
  type("text", "One");
  const saving = saveDraft();
  type("text", "One two");
  await saving;
  assert.equal(form().elements.text.value, "One two");
  assert.equal(has(app.compose), true);
});

test("a saved draft goes to the trash only after a yes", async () => {
  const dropped = [];
  server["draft/drop"] = ({ ID }) => void dropped.push(ID);
  await write({ draft: 9, text: "Hello" });
  button(pane, "Discard").click();
  await choose("Cancel");
  await vi.waitFor(() => assert.equal(box(), null));
  assert.ok(app.compose);
  button(pane, "Discard").click();
  await choose("Discard");
  await vi.waitFor(() => assert.equal(app.compose, null));
  assert.deepEqual(dropped, [9]);
});

// The server answers "stop" and "wait" at the same time, so the page gets them in any order.
for (const first of ["stop", "wait"])
  test(`a stopped mail comes back and is never "Sent" (${first} answers first)`, async () => {
    const stop = gate();
    const wait = gate();
    const answers = { stop, wait };
    const seen = [];
    const watch = new MutationObserver(() => seen.push(document.querySelector("#toast .said")?.textContent));
    watch.observe(document.querySelector("#toast"), { childList: true, subtree: true });
    server.send = () => ({ id: 5, ms: 1000 });
    server["send/wait"] = () => wait.wait.then(() => ({ note: "" }));
    server["send/stop"] = ({ ID }) => stop.wait.then(() => ID === 5);
    await write({ to: "ola@x.example" });
    type("text", "Hello");
    const sending = send();
    await vi.waitFor(() => assert.equal(app.outgoing, 1));
    assert.equal(form(), null);
    assert.deepEqual([toast(), kind()], ["Sending…", "waits"]);
    button(document.querySelector("#toast"), "Undo").click();
    answers[first].open();
    await new Promise((done) => setTimeout(done, 20));
    assert.equal(app.outgoing, 1, "the text is not safe before both answers are there");
    Object.values(answers).forEach((answer) => answer.open());
    await sending;
    watch.disconnect();
    assert.equal(form().elements.text.value, "Hello");
    assert.equal(has(app.compose), true, "it is still not saved");
    assert.equal(app.outgoing, 0);
    assert.deepEqual([toast(), kind()], ["Not sent", ""]);
    assert.ok(!seen.some((text) => /^Sent/.test(text)), seen.join());
  });

test("Undo comes too late, and the mail is sent", async () => {
  const wait = gate();
  server.send = () => ({ id: 5, ms: 1000 });
  server["send/wait"] = () => wait.wait.then(() => ({ note: "" }));
  server["send/stop"] = () => false;
  await write({ to: "ola@x.example", text: "Hello" });
  const sending = send();
  await vi.waitFor(() => assert.equal(app.outgoing, 1));
  button(document.querySelector("#toast"), "Undo").click();
  await vi.waitFor(() => assert.match(toast(), /Too late/));
  assert.equal(kind(), "bad");
  wait.open();
  await sending;
  assert.match(toast(), /^Sent/);
  assert.equal(app.compose, null);
});

test("a stopped mail comes back only one time, also if the connection breaks", async () => {
  const wait = gate();
  let opened = 0;
  page.composeView = () => {
    opened++;
    return composeView();
  };
  server.send = () => ({ id: 5, ms: 1000 });
  server["send/stop"] = () => true;
  server["send/wait"] = () =>
    wait.wait.then(() => {
      throw new Error("no connection");
    });
  await write({ to: "ola@x.example", text: "Hello" });
  const sending = send();
  await vi.waitFor(() => assert.equal(app.outgoing, 1));
  button(document.querySelector("#toast"), "Undo").click();
  await vi.waitFor(() => assert.ok(form()));
  wait.open();
  await sending;
  assert.equal(opened, 2);
  assert.deepEqual([toast(), kind()], ["Not sent", ""]);
});

test("Undo without a connection says so, and the mail is sent", async () => {
  const wait = gate();
  server.send = () => ({ id: 5, ms: 1000 });
  server["send/stop"] = () => {
    throw new Error("no connection");
  };
  server["send/wait"] = () => wait.wait.then(() => ({ note: "" }));
  await write({ to: "ola@x.example", text: "Hello" });
  const sending = send();
  await vi.waitFor(() => assert.equal(app.outgoing, 1));
  button(document.querySelector("#toast"), "Undo").click();
  await vi.waitFor(() => assert.equal(kind(), "bad"));
  wait.open();
  await sending;
  assert.match(toast(), /^Sent/);
});

test("a mail that the server refuses comes back and says why", async () => {
  server.send = () => ({ id: 5, ms: 0 });
  server["send/wait"] = () => {
    throw new Error("no connection");
  };
  await write({ to: "ola@x.example" });
  type("text", "Hello");
  await send();
  assert.equal(form().elements.text.value, "Hello");
  assert.notEqual(toast(), "");
  assert.equal(kind(), "bad");
});

test("another account brings its own signature", async () => {
  Object.assign(app.state.prefs, { "sign:1": "Work me", "sign:2": "Home me" });
  await write();
  assert.equal(form().elements.text.value, "\n\n-- \nWork me");
  assert.equal(has(app.compose), false, "a signature alone is nothing to save");
  type("text", "Hi\n\n-- \nWork me");
  pane.querySelector(".writer").click();
  [...document.querySelectorAll("[role=option]")].find((one) => one.textContent.includes("home")).click();
  assert.equal(form().elements.text.value, "Hi\n\n-- \nHome me");
  assert.equal(app.compose.account, 2);
});

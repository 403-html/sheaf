// "Send similar" makes a new mail from a mail that the user sent.
import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { toastBox } from "../static/base/ui.js";
import { GROUP } from "../static/base/values.js";
import { leaveCompose, showSave, similar, write } from "../static/compose/compose.js";
import { composeView } from "../static/compose/composeview.js";
import { app, page } from "../static/core/state.js";
import { address } from "../static/frame/menus.js";
import { renderTop } from "../static/frame/side.js";
import { renderRead } from "../static/reader/reader.js";
import { account, button, content, mail, start, visit } from "./mails.js";
import { server } from "./setup.js";

const pane = document.querySelector("#draft");
const read = document.querySelector("#read");
const field = (name) => pane.querySelector("form.compose").elements[name].value;
const state = () => pane.querySelector(".state").textContent;
const body = content({ to: ["Ola <ola@x.example>"], text: "Ask help@x.example now" });
const sent = (more) =>
  mail(1, {
    group: GROUP.OTHER,
    addr: "me@work.example",
    name: "Ola",
    subject: "Offer",
    date: 1750000000,
    body: { ...body, ...more },
  });
const items = (place) => {
  place.click();
  return [...document.querySelectorAll("#menu button")].map((item) => item.textContent);
};
beforeEach(() => {
  Object.assign(page, { renderSide() {}, renderList() {}, render() {}, refresh: async () => {} });
  Object.assign(page, { renderRead, renderTop, composeView, leaveCompose, showSave, similar, write, address });
  server.contacts = () => [];
  start({
    accounts: [
      account(1, "Work", {
        fromAddr: "me@work.example",
        username: "me@work.example",
        folders: [{ name: "Sent", role: "sent" }],
      }),
    ],
  });
  Object.assign(app, { maker: null, outgoing: 0 });
  pane.replaceChildren();
  renderTop();
  visit("sent");
});

test("the copy has the people, the subject and the text, but no files", async () => {
  app.current = sent({ files: [{ name: "plan.pdf", size: 9000 }] });
  await similar();
  assert.deepEqual([field("to"), field("subject"), field("text").trim()], ["Ola <ola@x.example>", "Offer", body.text]);
  assert.match(state(), /Draft, not sent.*Copy of your mail from 15 June 2025.*Files are not copied/);
  button(pane, "Close").click();
  await vi.waitFor(() => assert.equal(app.compose, null, "a copy without a change closes without a question"));
});

test("a new mail is no copy", async () => {
  await write();
  assert.match(state(), /Draft, not sent/);
  assert.doesNotMatch(state(), /Copy of/);
});

test("the copy of a mail with HTML says what is missing", async () => {
  server["mail/1/source"] = () => ({ text: "**Hello**", lost: true });
  app.current = sent({ html: "<b>Hello</b><table></table>" });
  await similar();
  assert.equal(field("text").trim(), "**Hello**");
  assert.match(state(), /Pictures and tables are not copied/);
});

test("a copy that fails says why", async () => {
  server["mail/1/source"] = () => {
    throw new Error("no connection");
  };
  app.current = sent({ html: "<b>Hello</b>" });
  await similar();
  assert.equal(app.compose, null);
  assert.equal(toastBox.className, "bad");
});

test("only mail of the user has the button, and its writer is me", async () => {
  app.current = sent();
  renderRead();
  assert.match(read.querySelector(".whom").textContent, /^me/);
  assert.ok(button(read, "Send similar"));
  visit("inbox");
  app.current = mail(2, { body });
  renderRead();
  assert.equal(button(read, "Send similar"), undefined);
  await similar();
  assert.equal(app.compose, null);
});

test("an address in the text opens a menu, and a new mail goes to it", async () => {
  app.current = sent({ text: "Ask help@x.example or see https://x.example/a@b.example now" });
  renderRead();
  assert.equal(read.querySelector(".text a").getAttribute("href"), "https://x.example/a@b.example");
  const places = read.querySelectorAll(".text .addr");
  assert.equal(places.length, 1, "the address in the link is no address");
  assert.deepEqual(items(places[0]), ["Write new mail", "Find mail from this address", "Copy address"]);
  document.querySelector("#menu button").click();
  await vi.waitFor(() => assert.ok(app.compose));
  assert.deepEqual([field("to"), field("text").trim()], ["help@x.example", ""]);
});

test("the sender of a suspicious mail gets no answer", () => {
  app.current = mail(3, { group: GROUP.SUSPICIOUS, body });
  visit("g/1");
  renderRead();
  assert.deepEqual(items(read.querySelector(".whom")), ["Find mail from this address", "Copy address"]);
});

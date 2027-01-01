// A mail with a link to a dangerous website opens without links and without an answer.
import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { toastBox } from "../static/base/ui.js";
import { GROUP } from "../static/base/values.js";
import { app, page } from "../static/core/state.js";
import { address } from "../static/frame/menus.js";
import { renderRead } from "../static/reader/reader.js";
import { settings } from "../static/settings/settings.js";
import { builtin, button, content, mail, start, visit } from "./mails.js";
import { server } from "./setup.js";

const read = document.querySelector("#read");
const list = document.querySelector("#list");
let last = 0; // the reader does not draw the same mail twice
const open = (body, more) => {
  app.current = mail(++last, { body: content({ html: "<a href='x'>Pay</a>", ...body }), ...more });
  renderRead();
  return { frame: read.querySelector("iframe").getAttribute("sandbox"), reply: button(read, "Reply") };
};
beforeEach(() => {
  Object.assign(page, { address, render() {}, renderTop() {}, renderSide() {}, renderRead });
  page.renderList = () => list.replaceChildren(...settings("layout"));
  start({ sites: { on: false }, builtins: [builtin("Starred")] });
  visit("inbox");
});

test("a dangerous website turns off the links and the answer", () => {
  const fine = open({});
  assert.match(fine.frame, /allow-popups/);
  assert.doesNotMatch(fine.frame, /allow-scripts|allow-same-origin/);
  assert.ok(fine.reply);
  const bad = open({ bad: [{ host: "pay.bad.example", list: "CERT Polska" }] });
  assert.equal(bad.frame, "");
  assert.equal(bad.reply, undefined);
  assert.match(read.textContent, /Dangerous website: pay\.bad\.example/);
});

test("a website on a list of the community has only a note", () => {
  const odd = open({ odd: [{ host: "odd.example", list: "PhishDestroy" }] });
  assert.match(odd.frame, /allow-popups/);
  assert.ok(odd.reply);
  assert.match(read.textContent, /Be careful: odd\.example is on a community list.*PhishDestroy/);
  assert.doesNotMatch(read.textContent, /Dangerous website/);
});

test("suspicious mail and spam have no links", () => {
  for (const group of [GROUP.SUSPICIOUS, GROUP.SPAM]) assert.equal(open({}, { group }).frame, "");
});

test("the switch loads the list, says how many websites it has, and goes back if that fails", async () => {
  const line = () => list.querySelector('[data-word="sites"]');
  const isOn = () => line().getAttribute("aria-checked");
  visit("settings/layout");
  page.renderList();
  let finish = null;
  server.sites = ({ On }) =>
    new Promise(
      (done) => (finish = () => done({ on: On, lists: [{ name: "CERT Polska", count: 5, at: 1, error: "" }] })),
    );
  line().click();
  assert.equal(isOn(), "true");
  await vi.waitFor(() => assert.ok(finish));
  finish();
  await vi.waitFor(() => assert.match(list.textContent, /CERT Polska: 5 websites/));
  server.sites = () => {
    throw new Error("no connection");
  };
  line().click();
  await vi.waitFor(() => assert.equal(toastBox.className, "bad"));
  assert.equal(isOn(), "true", "the switch goes back");
});

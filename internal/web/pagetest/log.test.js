import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { app, page } from "../static/core/state.js";
import { log } from "../static/rules/log.js";
import { button, start } from "./mails.js";
import { server } from "./setup.js";

const list = document.querySelector("#list");
const form = () => document.querySelector("dialog.box");
const show = () => list.replaceChildren(...log());
const batch = (id, account) => ({ id, account, title: "Shop: order *", moved: 2, undone: 0, to: 0, at: 1 });
beforeEach(() => {
  Object.assign(page, { refresh: async () => {}, renderTop() {} });
  start({ batches: [batch(1, 1), batch(2, 2)], logSize: { 1: 2048, 2: 1024 } });
});

test("an empty log has nothing to clean", () => {
  app.state.batches = [];
  show();
  assert.equal(button(list, "Clean the log"), undefined);
});

test("the log shows its size and the entries of the chosen account", () => {
  show();
  assert.match(list.querySelector(".bar").textContent, /3.KB/);
  app.account = 2;
  show();
  assert.match(list.querySelector(".bar").textContent, /1.KB/);
  assert.equal(list.querySelectorAll(".row").length, 1);
});

// Only the user cleans the log, and a look at the numbers changes nothing.
test("the log is cleaned only after a second yes", async () => {
  const cleaned = [];
  server["log/count"] = ({ days }) => ({ entries: days ? 0 : 2, mails: days ? 0 : 4 });
  server["log/clean"] = (request) => {
    cleaned.push(request);
    return { entries: 2, mails: 4 };
  };
  show();
  const clean = () => form().querySelector(".textbtn");
  const everything = async () => {
    button(list, "Clean the log").click();
    await vi.waitFor(() => assert.match(form().textContent, /0/));
    assert.equal(clean().disabled, true, "nothing is so old");
    button(form(), "Everything").click();
    await vi.waitFor(() => assert.equal(clean().disabled, false));
  };
  await everything();
  button(form(), "Cancel").click();
  await vi.waitFor(() => assert.equal(form(), null));
  assert.deepEqual(cleaned, []);
  await everything();
  clean().click();
  await vi.waitFor(() => assert.deepEqual(cleaned, [{ account: 0, days: 0 }]));
});

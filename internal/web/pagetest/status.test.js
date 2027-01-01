import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { setLang } from "../static/base/l10n.js";
import { toastBox } from "../static/base/toast.js";
import { GROUP } from "../static/base/values.js";
import { scan } from "../static/core/scan.js";
import { app, page } from "../static/core/state.js";
import { tell, tellWindow } from "../static/core/tell.js";
import { renderTop } from "../static/frame/side.js";
import { account, group, start } from "./mails.js";
import { server } from "./setup.js";

const WHY = "the mail server closed the connection during the login. The app tries again at the next scan";
const broken = () => [account(1, "Work"), account(2, "Private", { lastError: WHY })];
const status = () => document.querySelector("#status");

beforeEach(() => {
  for (const name of ["render", "renderList"]) page[name] = () => {};
  Object.assign(page, { refresh: async () => {}, renderTop, scan });
  toastBox.hidden = true;
  start();
  renderTop();
});

test("the status names the account that did not answer, and why", () => {
  app.state.accounts = broken();
  renderTop();
  assert.equal(status().className, "bad");
  assert.match(status().textContent, /Private/);
  assert.equal(status().dataset.tip, `Private: ${WHY}`);
  app.account = 1;
  renderTop();
  assert.equal(status().className, "", "the other account is fine");
});

test("the reason is in the language of the user", async (context) => {
  context.onTestFinished(() => setLang("en"));
  await setLang("pl");
  app.state.accounts = broken();
  renderTop();
  assert.match(status().textContent, /Nie sprawdzono: Private/);
  assert.match(status().dataset.tip, /^Private: serwer poczty przerwał/);
});

test("the status shows how far the work is", () => {
  app.scanning = true;
  tell("Work: reading 120 of 300 new mails");
  assert.match(status().textContent, /120 .* 300/);
  assert.equal(status().className, "on");
  assert.equal(status().querySelector("i").style.getPropertyValue("--done"), "0.4");
  assert.equal(status().disabled, true, "a second click must not start a second scan");
  tell("Work: connecting");
  assert.equal(status().className, "on blind");
});

test("only a scan that the user started tells about an error", async () => {
  server.scan = () => ({ errors: ["Private: " + WHY] });
  await scan(true);
  assert.equal(toastBox.hidden, true);
  status().click();
  await vi.waitFor(() => assert.equal(toastBox.className, "bad"));
  assert.match(toastBox.textContent, /Private: the mail server closed/);
  server.scan = () => ({ errors: [], new: 2 });
  [...toastBox.querySelectorAll("button")].find((button) => button.textContent === "Try again").click();
  await vi.waitFor(() => assert.match(toastBox.textContent, /2 new/));
  assert.equal(toastBox.className, "");
});

test("news during a scan starts one more scan", async () => {
  let scans = 0;
  server.scan = async () => {
    if (++scans === 1) await Promise.all([scan("again"), scan("again"), scan(true)]);
    return { errors: [] };
  };
  await scan(true);
  assert.equal(scans, 2);
});

// The title of the window tells how many mails came while the user was away.
test("the window counts new mail, without spam and suspicious mail", async (context) => {
  const told = [];
  server["window/news"] = ({ N: number }) => void told.push(number);
  const focus = vi.spyOn(document, "hasFocus").mockReturnValue(true);
  context.onTestFinished(() => focus.mockRestore());
  const rows = [GROUP.PATTERNS, GROUP.SPAM, GROUP.SUSPICIOUS].map((number) => group(number, { 1: 99 }));
  app.state.rows = rows;
  app.state.window = {};
  const arrive = (number) => {
    app.state.fresh = { [rows[0].key]: { 1: number }, [rows[1].key]: { 1: 50 }, [rows[2].key]: { 1: 9 } };
    tellWindow();
  };
  arrive(0);
  arrive(2);
  assert.deepEqual(told, [], "the user looks at the window");
  focus.mockReturnValue(false);
  arrive(5);
  arrive(6);
  assert.deepEqual(told, [3, 4]);
  dispatchEvent(new Event("focus"));
  dispatchEvent(new Event("focus"));
  assert.deepEqual(told, [3, 4, 0], "a look clears it once");
});

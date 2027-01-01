// The question for a restart, when a new version is ready.
import assert from "node:assert/strict";
import { afterEach, beforeEach, test, vi } from "vitest";

import { toast, toastBox } from "../static/base/toast.js";
import { app, page } from "../static/core/state.js";
import { tellNew } from "../static/core/tell.js";
import { askRestart, getNew, restart } from "../static/frame/status.js";
import { start } from "./mails.js";
import { server } from "./setup.js";

const SECOND = 1000;
const READY = { now: "0.1.0", version: "0.2.0", step: "ready", byHand: false };
const asks = () => !toastBox.hidden && /0\.2\.0 is ready/.test(toastBox.textContent);
const click = (name) =>
  [...toastBox.querySelectorAll("button")]
    .find((button) => (button.getAttribute("aria-label") ?? button.textContent) === name)
    .click();
let hidden;
const look = (isOpen) => {
  hidden.mockReturnValue(!isOpen);
  document.dispatchEvent(new Event("visibilitychange"));
};
const arrive = (update = READY) => {
  app.state.window = { update };
  tellNew();
};

beforeEach(() => {
  vi.useFakeTimers();
  hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(false);
  Object.assign(page, { askRestart, getNew, restart });
  toastBox.hidden = true;
  start();
  Object.assign(app, { compose: null, outgoing: 0, restarting: false, busy: 0, scanning: false, queue: [] });
  look(false); // each test starts with a new opening of the window
  look(true);
});
afterEach(() => {
  app.state.window = {};
  tellNew();
  vi.runOnlyPendingTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

test("an open window asks when the new version is ready, and not before", () => {
  arrive({ ...READY, step: "new" });
  assert.equal(asks(), false);
  arrive();
  assert.equal(asks(), true);
  vi.advanceTimersByTime(60 * SECOND);
  assert.equal(asks(), true, "it stays");
});

test("after a close it asks again only at the next opening of the window", () => {
  arrive();
  click("Close");
  tellNew();
  vi.advanceTimersByTime(60 * SECOND);
  assert.equal(asks(), false);
  look(false);
  assert.equal(asks(), false);
  look(true);
  assert.equal(asks(), true);
});

test("a closed window asks when it opens", () => {
  look(false);
  arrive();
  assert.equal(asks(), false);
  look(true);
  assert.equal(asks(), true);
});

test("a question that is still open does not come a second time", () => {
  arrive();
  look(false);
  look(true);
  click("Close");
  vi.advanceTimersByTime(60 * SECOND);
  assert.equal(asks(), false);
});

test("it waits for an open mail, a mail on its way and another message", () => {
  app.compose = {};
  arrive();
  vi.advanceTimersByTime(5 * SECOND);
  assert.equal(asks(), false, "the user writes");
  look(true);
  assert.equal(vi.getTimerCount(), 1, "one clock, also after more openings");
  Object.assign(app, { compose: null, outgoing: 1 });
  vi.advanceTimersByTime(5 * SECOND);
  assert.equal(asks(), false, "the user can still take the mail back");
  app.outgoing = 0;
  toast("No connection", { bad: true });
  vi.advanceTimersByTime(5 * SECOND);
  assert.match(toastBox.textContent, /No connection/);
  click("Close");
  vi.advanceTimersByTime(SECOND);
  assert.equal(asks(), true);
});

test("another message over the question counts as closed", () => {
  arrive();
  toast("Archived");
  look(false);
  vi.advanceTimersByTime(60 * SECOND);
  look(true);
  assert.equal(asks(), true);
});

test("a click restarts, and nothing asks again during the wait", async () => {
  const told = [];
  server["window/update"] = ({ Do: action }) => {
    told.push(action);
    return READY;
  };
  arrive();
  app.busy = 1;
  click("Restart");
  look(false);
  look(true);
  await vi.advanceTimersByTimeAsync(20 * SECOND);
  assert.equal(asks(), false);
  assert.deepEqual(told, [], "a move still runs");
  app.busy = 0;
  await vi.advanceTimersByTimeAsync(SECOND);
  assert.deepEqual(told, ["restart"]);
});

test("a download after a click ends with the question", async () => {
  const told = [];
  server["window/update"] = ({ Do: action }) => {
    told.push(action);
    return READY;
  };
  arrive({ ...READY, step: "new" });
  await getNew();
  assert.deepEqual(told, ["get"]);
  assert.equal(asks(), true);
});

test("the page without a window never asks", () => {
  app.state = null;
  askRestart();
  assert.equal(asks(), false);
  start();
});

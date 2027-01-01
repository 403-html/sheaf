import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { toastBox } from "../static/base/toast.js";
import { saveDraft } from "../static/compose/compose.js";
import { undo } from "../static/core/run.js";
import { app, page } from "../static/core/state.js";
import { open } from "../static/reader/open.js";
import { server } from "./setup.js";

const offline = () => {
  throw new Error("no connection");
};
beforeEach(() => {
  for (const path of Object.keys(server)) delete server[path];
  Object.assign(app, { state: { accounts: [], prefs: {}, rows: [], builtins: [], batches: [] }, compose: null });
  for (const name of ["refresh", "render", "renderTop", "renderList", "renderRead"]) page[name] = () => {};
});

test("an undo that fails shows the reason", async () => {
  server.batch = offline;
  await undo([1]);
  assert.match(toastBox.textContent, /The app is not running/);
  assert.equal(toastBox.className, "bad");
  assert.equal(app.busy, 0);
});

test("an undo without a connection ends, also if the page cannot load again", async () => {
  server.batch = offline;
  page.refresh = async () => offline();
  await undo([1]);
  assert.equal(toastBox.className, "bad");
});

test("Try again shows a mail after the connection is back", async () => {
  const mail = { id: 7, group: 1, seen: true };
  server["mail/7"] = offline;
  await open(mail);
  assert.ok(mail.error);
  server["mail/7"] = () => ({ text: "Hi" });
  server["mail/7/thread"] = () => [];
  await open(mail);
  assert.equal(mail.body.text, "Hi");
  assert.ok(!mail.error);
});

const draftOf = (text) => ({ account: 1, to: "", cc: "", bcc: "", subject: "", text, files: [], start: "" });

test("text that comes while a draft is saved stays, also if the server gives no number", async () => {
  const draft = (app.compose = draftOf("one"));
  server["draft/save"] = () => {
    draft.text = "one two";
    return {};
  };
  await saveDraft();
  assert.equal(app.compose, draft);
});

test("a saved draft without a number closes, because a second save would make a copy", async () => {
  app.compose = draftOf("one");
  server["draft/save"] = () => ({});
  await saveDraft();
  assert.equal(app.compose, null);
});

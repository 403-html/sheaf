import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { toast, toastBox } from "../static/base/toast.js";
import { GROUP } from "../static/base/values.js";
import { saveDraft } from "../static/compose/compose.js";
import { start } from "../static/core/load.js";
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

const cannotLoad = async () => {
  throw new Error("the page cannot load");
};

test("an undo that fails shows the first reason, also if the page cannot load again", async () => {
  server.batch = offline;
  page.refresh = cannotLoad;
  await undo([1]);
  assert.match(toastBox.textContent, /The app is not running/);
});

test("the page tries again until the first load works", async () => {
  let tries = 0;
  let bars = 0;
  page.renderTop = () => bars++;
  page.refresh = async () => {
    assert.equal(bars, tries); // without the top bar, nobody can see the message
    if (++tries < 3) throw new Error("not ready");
    assert.match(toastBox.textContent, /not ready/);
    assert.equal(toastBox.className, "bad");
  };
  await start(0);
  assert.equal(tries, 3);
  assert.equal(toastBox.hidden, true);
});

test("a first load that works leaves a message of the page", async () => {
  toast("Hello");
  await start(0);
  assert.equal(toastBox.hidden, false);
  toast("");
});

test("an undo that works tells if the page cannot load again", async () => {
  server.batch = () => [{ restored: 1, missing: 0, errors: [] }];
  page.refresh = cannotLoad;
  await undo([1]);
  assert.match(toastBox.textContent, /the page cannot load/);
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

const draftMail = () => ({ id: 8, group: GROUP.OTHER, account: 1, seen: true, subject: "S" });
const bodyOf = (text) => ({ text, to: ["a@b.example"], cc: [], bcc: [], files: [] });

test("a saved draft opens in the editor", async (context) => {
  location.hash = "#drafts";
  context.after(() => (location.hash = ""));
  const written = [];
  page.write = async (draft) => written.push(draft);
  server["mail/8"] = offline;
  await open(draftMail());
  assert.equal(written.length, 0, "a draft that did not load stays closed");
  server["mail/8"] = () => bodyOf("Hi");
  await open(draftMail());
  assert.deepEqual(
    written.map(({ draft, text, to }) => ({ draft, text, to })),
    [{ draft: 8, text: "Hi", to: "a@b.example" }],
  );
});

test("a draft opens after its text did not come the first time", async (context) => {
  location.hash = "#drafts";
  context.after(() => (location.hash = ""));
  let count = 0;
  page.write = async () => count++;
  server["mail/8"] = () => ({ ...bodyOf("Hi"), html: "<b>Hi</b>" });
  server["mail/8/source"] = offline;
  const mail = draftMail();
  await open(mail);
  assert.ok(mail.error);
  server["mail/8/source"] = () => ({ text: "**Hi**", lost: false });
  await open(mail);
  assert.equal(count, 1);
  assert.ok(!mail.error);
});

test("other mail does not open in the editor", async () => {
  page.write = () => assert.fail("this mail is not a draft");
  server["mail/7"] = () => bodyOf("Hi");
  server["mail/7/thread"] = () => [];
  const mail = { id: 7, group: 1, account: 1, seen: true };
  await open(mail);
  assert.equal(app.current, mail);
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

test("the next save replaces a saved draft, and its files come from there", async () => {
  const file = { name: "a.txt", size: 1, file: new File(["a"], "a.txt"), take: 0 };
  const draft = (app.compose = { ...draftOf("one"), files: [file] });
  server["draft/save"] = () => ({ draft: 5 });
  await saveDraft();
  assert.equal(draft.draft, 5);
  assert.deepEqual(file, { name: "a.txt", size: 1, keep: 0 });
});

for (const { name, files, number } of [
  { name: "a new draft", files: [], number: 0 },
  { name: "a draft with new files", files: [{ name: "a", size: 1 }], number: 0 },
  {
    name: "a draft with old files, which are only there,",
    files: [
      { name: "a", size: 1, keep: 0 },
      { name: "b", size: 1 },
    ],
    number: 9,
  },
])
  test(`${name} without a number keeps the right old draft`, async () => {
    const draft = (app.compose = { ...draftOf("one"), draft: 9, files: files.map((file) => ({ ...file })) });
    server["draft/save"] = () => {
      draft.text = "one two";
      return {};
    };
    await saveDraft();
    assert.equal(draft.draft, number);
    assert.deepEqual(draft.files, files);
  });

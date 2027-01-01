// A file with the settings, groups and rules: the page shows what changes before it changes anything.
import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { toastBox } from "../static/base/ui.js";
import { app, page } from "../static/core/state.js";
import { transfer } from "../static/settings/transfer.js";
import { button, start } from "./mails.js";
import { server } from "./setup.js";

const list = document.querySelector("#list");
const box = () => document.querySelector("dialog.box");
const said = () => toastBox.querySelector(".said").textContent;
const nothing = { settings: 0, groups: [], changed: 0, rules: 0, other: 0, spam: 0, skipped: 0, safe: [] };
const changes = { ...nothing, settings: 1, groups: ["Trips"], rules: 2, spam: 1, skipped: 1, safe: ["safe.example"] };
let asked = [];
let result = {};
const give = async (text, size = text.length) => {
  const pick = list.querySelector("input[type=file]");
  const file = { size, text: async () => text };
  Object.defineProperty(pick, "files", { value: [file], configurable: true });
  pick.dispatchEvent(new Event("change"));
};
const opened = () => vi.waitFor(() => assert.ok(box()));
beforeEach(() => {
  asked = [];
  result = changes;
  server.import = (request) => {
    asked.push(request);
    return result;
  };
  for (const name of ["render", "renderTop", "renderSide", "renderList", "renderRead"]) page[name] = () => {};
  page.applyLang = async () => {};
  start();
  toastBox.hidden = true;
  list.replaceChildren(transfer());
});

test("the page shows all changes, warns about safe senders, and imports after a yes", async () => {
  let loads = 0;
  page.loadState = async () => void loads++;
  await give("{}");
  await opened();
  for (const text of [
    /New groups: Trips/,
    /New rules: 2/,
    /rules for spam: 1/,
    /leaves them out: 1/,
    /Settings that change: 1/,
  ])
    assert.match(box().textContent, text);
  assert.equal(box().querySelector(".alarm").hidden, false);
  assert.match(box().querySelector(".alarm").textContent, /never warn you.*safe\.example/);
  assert.ok(asked.every((request) => !request.Do));
  button(box(), "Import").click();
  await vi.waitFor(() => assert.match(said(), /Imported/));
  assert.deepEqual(asked.at(-1), { File: "{}", Settings: true, Groups: true, Rules: true, Do: true });
  assert.equal(loads, 1);
});

test("a part can stay out, and Cancel changes nothing", async () => {
  await give("{}");
  await opened();
  result = { ...changes, settings: 0, safe: [] };
  const part = box().querySelector('[data-part="Settings"]');
  part.checked = false;
  part.dispatchEvent(new Event("change"));
  await vi.waitFor(() => assert.doesNotMatch(box().textContent, /Settings that change/));
  assert.equal(asked.at(-1).Settings, false);
  assert.equal(box().querySelector(".alarm").hidden, true);
  button(box(), "Cancel").click();
  assert.ok(asked.every((request) => !request.Do));
});

test("a file without a change cannot be imported", async () => {
  result = nothing;
  await give("{}");
  await opened();
  assert.match(box().textContent, /Nothing new/);
  button(box(), "Import").click();
  assert.ok(box());
  assert.equal(asked.length, 1);
});

test("a wrong file says so, and a file that is too big never goes to the server", async () => {
  server.import = ({ File }) => {
    asked.push(File);
    throw new Error("no connection");
  };
  await give("x", 4e6);
  await vi.waitFor(() => assert.equal(toastBox.className, "bad"));
  assert.deepEqual(asked, [""]);
  assert.equal(box(), null);
});

test("the window saves the export itself, and can get a file from the system", async () => {
  app.state.window = true;
  server["window/given"] = () => "{}";
  server["window/export"] = () => "Sheaf.sheaf";
  list.replaceChildren(transfer());
  await opened();
  button(box(), "Cancel").click();
  button(list, "Export").click();
  await vi.waitFor(() => assert.match(said(), /Saved in your downloads folder: Sheaf\.sheaf/));
});

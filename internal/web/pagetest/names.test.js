import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { app, page } from "../static/core/state.js";
import { editGroup } from "../static/rules/groupedit.js";
import { shelveAll } from "../static/rules/shelve.js";
import { account, button, start } from "./mails.js";
import { server } from "./setup.js";

const form = () => document.querySelector("dialog.box");
const warning = () => form().querySelector(".slash").textContent;
const write = (field, text) => {
  field.value = text;
  field.dispatchEvent(new Event("input"));
};
beforeEach(() => {
  for (const name of ["refresh", "renderTop", "renderSide", "renderList"]) page[name] = () => {};
  start({
    builtins: [
      { name: "Bank", also: [], except: [] },
      { name: "own1", title: "Work/Taxes", also: [], except: [] },
    ],
  });
});

// Some providers make a subfolder of "a/b".
test("a group name with a / shows a warning, but it is possible", async () => {
  let saved = null;
  server["group/save"] = (change) => {
    saved = change;
    return "own2";
  };
  server.pref = () => null;
  const done = editGroup();
  const name = form().querySelector("#group-name");
  assert.equal(warning(), "");
  write(name, "Home/Bills");
  assert.match(warning(), /subfolder/);
  write(name, "Home Bills");
  assert.equal(warning(), "");
  write(name, "Home/Bills");
  button(form(), "Create").click();
  await done;
  assert.equal(saved.Title, "Home/Bills");
});

test("a group name can be used only once", () => {
  editGroup();
  write(form().querySelector("#group-name"), " bank ");
  button(form(), "Create").click();
  assert.ok(form(), "the form stays open");
  assert.notEqual(form().querySelector("[role=alert]").textContent, "");
});

test("a new folder with a / waits for a better name", async () => {
  app.state.accounts = [account(1, "Work")];
  server.shelve = () => [
    { account: 1, group: "Bank", places: { "": 3 } },
    { account: 1, group: "own1", places: { "": 2 } },
  ];
  shelveAll();
  await vi.waitFor(() => assert.ok(form()));
  const move = form().querySelector(".textbtn");
  const [bank, own] = form().querySelectorAll("input.field");
  const sure = [...form().querySelectorAll("label.sure input")].at(-1);
  assert.equal(move.disabled, true, "the user must say yes first");
  sure.click();
  assert.equal(move.disabled, true, "Work/Taxes is not a good folder name");
  write(own, "Taxes");
  assert.equal(move.disabled, false);
  write(bank, "Bank/2026");
  assert.match(warning(), /already have/);
  assert.equal(move.disabled, true);
  write(bank, " ");
  assert.equal(move.disabled, true, "a folder needs a name");
  write(bank, "Money");
  assert.deepEqual([warning(), move.disabled], ["", false]);
});

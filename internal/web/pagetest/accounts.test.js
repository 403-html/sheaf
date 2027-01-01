import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { app, page } from "../static/core/state.js";
import { openAccount } from "../static/settings/accounts.js";
import { renderAccount } from "../static/settings/accountview.js";
import { settings } from "../static/settings/settings.js";
import { account, button, start } from "./mails.js";
import { server } from "./setup.js";

const list = document.querySelector("#list");
const read = document.querySelector("#read");
const field = (name) => read.querySelector(`[name=${name}]`);
const named = (label) => read.querySelector(`[aria-label="${label}"]`);
const boxes = () => read.querySelector("#boxes");
const spam = () => [...boxes().querySelectorAll(".token")].map((token) => token.textContent);
const type = (input, text, event = "input") => {
  input.value = text;
  input.dispatchEvent(new Event(event, { bubbles: true }));
};
const submit = (form) => form.dispatchEvent(new Event("submit", { cancelable: true, bubbles: true }));
const folder = (name, role = "", local = true) => ({ name, role, local });
const work = {
  username: "me@work.example",
  kind: "work",
  host: "imap.work.example",
  port: 993,
  security: "tls",
  fromName: "Me",
  fromAddr: "me@work.example",
  smtpHost: "smtp.work.example",
  smtpPort: 465,
  smtpSecurity: "tls",
  folders: [folder("Sent", "sent", false), folder("Trash", "trash", false), folder("Shops"), folder("Old")],
};
let sent = [];
beforeEach(() => {
  sent = [];
  page.renderRead = () => (app.maker ? renderAccount() : read.replaceChildren());
  page.renderList = () => list.replaceChildren(...settings("accounts"));
  for (const name of ["render", "renderTop", "renderSide", "scan", "refresh"]) page[name] = () => {};
  page.refresh = async () => page.renderList();
  server["account/1/folders"] = () => ({
    id: 1,
    all: ["INBOX", "Sent", "Trash", "Shops", "Old", "Spam", "Junk"],
    archive: "",
    spam: ["Spam"],
    rulesOff: [],
  });
  const changes = {
    "account/name": ({ Name }) => ({ name: Name }),
    "account/sending": ({ fromName }) => ({ fromName }),
    "account/folders": () => ({}),
  };
  for (const [path, change] of Object.entries(changes))
    server[path] = (request) => {
      sent.push([path, request]);
      Object.assign(app.state.accounts[0], change(request));
      return {};
    };
  app.compose = app.addForm = null;
  start({ accounts: [account(1, "Work", work), account(2, "Private", { username: "me@home.example" })] });
});

test("one account opens next to the list, and its row is marked", async () => {
  await openAccount(1);
  assert.equal(read.querySelector("h2").textContent, "Work");
  assert.equal(list.querySelectorAll("button.account[aria-current]").length, 1);
  const titles = [...read.querySelectorAll("h3")].map((title) => title.textContent);
  assert.deepEqual(titles, ["General", "Sending", "Signature", "Folders", "Incoming (IMAP)", "Remove account"]);
});

test("a new name shows everywhere, and an empty one goes back", async () => {
  await openAccount(1);
  type(named("Name"), "  ", "change");
  assert.equal(named("Name").value, "Work");
  assert.deepEqual(sent, []);
  type(named("Name"), " Office ", "change");
  await vi.waitFor(() => assert.equal(read.querySelector("h2").textContent, "Office"));
  assert.deepEqual(sent, [["account/name", { ID: 1, Name: "Office" }]]);
  assert.match(list.querySelector("button.account").textContent, /Office/);
});

test("the sender can be saved after a change, with the same server", async () => {
  await openAccount(1);
  const form = () => field("fromName").form;
  assert.equal(button(form(), "Save").disabled, true);
  type(field("fromName"), "New Me");
  assert.equal(button(form(), "Save").disabled, false);
  submit(form());
  await vi.waitFor(() => assert.equal(sent.length, 1));
  const [[, request]] = sent;
  assert.deepEqual([request.id, request.fromName, request.smtpPort], [1, "New Me", 465]);
  await vi.waitFor(() => assert.equal(button(form(), "Save").disabled, true));
});

test("text that is not saved yet stays when another part is saved", async () => {
  server.pref = () => null;
  await openAccount(1);
  type(named("Signature"), "Best wishes");
  type(field("fromName"), "New Me");
  type(named("Name"), "Office", "change");
  await vi.waitFor(() => assert.equal(read.querySelector("h2").textContent, "Office"));
  assert.deepEqual([named("Signature").value, field("fromName").value], ["Best wishes", "New Me"]);
  submit(field("fromName").form);
  await vi.waitFor(() => assert.equal(button(field("fromName").form, "Save").disabled, true));
  assert.equal(named("Signature").value, "Best wishes");
  assert.equal(button(named("Signature").form, "Save").disabled, false);
});

test("a missing server opens the part that has its field", async () => {
  await openAccount(1);
  const part = field("smtpHost").closest("details");
  assert.equal(part.open, false);
  field("smtpHost").dispatchEvent(new Event("invalid"));
  assert.equal(part.open, true);
});

test("spam folders: add and remove, but never Sent or Trash", async () => {
  await openAccount(1);
  assert.deepEqual(spam(), ["Spam"]);
  button(boxes(), "Add").click();
  const choices = [...document.querySelectorAll("[role=menuitem]")];
  assert.deepEqual(
    choices.map((choice) => choice.textContent),
    ["Shops", "Old", "Junk"],
  );
  choices[2].click();
  assert.deepEqual(spam(), ["Spam", "Junk"], "it shows at once");
  await vi.waitFor(() => assert.deepEqual(sent[0]?.[1].spam, ["Spam", "Junk"]));
  button(boxes(), "Remove Spam").click();
  await vi.waitFor(() => assert.deepEqual(sent[1]?.[1].spam, ["Junk"]));
});

test("a failed save brings the folder back", async () => {
  server["account/folders"] = () => {
    throw new Error("no connection");
  };
  await openAccount(1);
  button(boxes(), "Remove Spam").click();
  assert.deepEqual(spam(), []);
  await vi.waitFor(() => assert.deepEqual(spam(), ["Spam"]));
});

test("rules can skip a folder, and the part stays open", async () => {
  app.state.prefs["kept:1"] = "Old";
  await openAccount(1);
  const part = () => boxes().querySelector("details");
  assert.match(boxes().textContent, /Kept by your provider.*Old/);
  assert.equal(part().querySelectorAll("[role=switch]").length, 1);
  part().open = true;
  named("Shops").click();
  await vi.waitFor(() => assert.deepEqual(sent[0]?.[1].rulesOff, ["Shops"]));
  assert.equal(part().open, true);
  assert.equal(named("Shops").getAttribute("aria-checked"), "false");
  named("Shops").click();
  await vi.waitFor(() => assert.deepEqual(sent[1]?.[1].rulesOff, []));
});

test("an account is removed only after a second yes, and Cancel has the focus", async () => {
  let removed = null;
  server["account/remove"] = (request) => {
    removed = request;
    return {};
  };
  await openAccount(1);
  const form = () => document.querySelector("dialog.box");
  const ask = () => [...read.querySelectorAll(".textbtn")].at(-1).click();
  ask();
  assert.equal(document.activeElement.textContent, "Cancel");
  document.activeElement.click();
  await vi.waitFor(() => assert.equal(form(), null));
  assert.equal(removed, null);
  ask();
  button(form(), "Remove account").click();
  await vi.waitFor(() => assert.deepEqual(removed, { ID: 1 }));
  assert.equal(app.maker, null);
});

const servers = {
  username: "me@example.com",
  host: "imap.example.com",
  port: 993,
  security: "tls",
  smtpHost: "smtp.example.com",
  smtpPort: 587,
  smtpSecurity: "starttls",
};
const add = async () => {
  await openAccount(0);
  assert.equal(document.activeElement, field("fromAddr"));
  type(field("fromAddr"), "me@example.com", "change");
};

test("a new account gets its servers from the address", async () => {
  let request = null;
  server.discover = () => ({ ...servers, source: "provider" });
  server["account/add"] = (values) => {
    request = values;
    throw new Error("no");
  };
  await add();
  await vi.waitFor(() => assert.equal(field("host").value, "imap.example.com"));
  const form = field("host").form;
  assert.equal(form.querySelector("details").open, false);
  field("password").value = "test";
  field("name").value = "Mine";
  submit(form);
  await vi.waitFor(() => assert.ok(request));
  assert.deepEqual(request, {
    ...servers,
    fromAddr: "me@example.com",
    password: "test",
    name: "Mine",
    kind: "private",
  });
  await vi.waitFor(() => assert.equal(button(form, "Add account").disabled, false), "the user can try again");
});

test("without a result, the user types the servers", async () => {
  server.discover = () => {
    throw new Error("no connection");
  };
  await add();
  await vi.waitFor(() => assert.equal(field("host").closest("details").open, true));
});

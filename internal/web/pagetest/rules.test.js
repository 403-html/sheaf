import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { GROUP } from "../static/base/values.js";
import { rowTools } from "../static/core/decide.js";
import { app, page } from "../static/core/state.js";
import { renderMaker } from "../static/rules/maker.js";
import { newRule } from "../static/rules/newrule.js";
import { rules } from "../static/rules/rules.js";
import { button, group, start } from "./mails.js";
import { server } from "./setup.js";

const list = document.querySelector("#list");
const read = document.querySelector("#read");
const rows = () => [...list.querySelectorAll(".row")];
const rowOf = (text) => rows().find((row) => row.textContent.includes(text));
const fields = () => [...read.querySelectorAll("input.field")];
const act = (value) => read.querySelector(`[data-value="${value}"]`).click();
const save = () => button(read, "Save");
const type = (input, text) => {
  input.value = text;
  input.dispatchEvent(new Event("input"));
};
const patternRule = { id: 1, account: 0, sender: "news@shop.example", pattern: "order *", action: "archive" };
const sweep = { id: 2, account: 0, field: "domain", value: "prize.example", pattern: "**" };
const builtin = (name, more) => ({ name, off: false, auto: false, also: [], except: [], terms: {}, ...more });
let built = "";
let sent = [];

beforeEach(() => {
  built = "";
  sent = [];
  page.renderRead = () => (app.maker ? renderMaker() : read.replaceChildren());
  page.renderList = () => list.replaceChildren(...rules(built));
  page.render = page.renderList;
  page.renderTop = page.renderSide = () => {};
  page.refresh = async () => page.renderList();
  server["rule/edit/preview"] = ({ Pattern }) => ({ pattern: Pattern, count: 3 });
  server["sweep/preview"] = () => ({ words: ["**"], count: 2 });
  for (const path of ["rule/edit", "rule/swap", "sweep/make", "builtin"])
    server[path] = (request) => {
      sent.push([path, request]);
      return {};
    };
  app.maker = null;
  app.builtinEdit = "";
  start({
    rules: [patternRule],
    sweeps: [sweep],
    marks: [],
    left: [],
    used: {},
    builtins: [
      ...["Security", "HR", "People", "Suspicious"].map((name) => builtin(name)),
      builtin("Bank", { also: ["mybank.example"] }),
    ],
  });
  page.renderRead();
  page.renderList();
  return () => (app.queue = []);
});

test("the list shows all rules, or one kind", () => {
  const filter = (kind) => list.querySelector(`.filters [data-value="${kind}"]`);
  assert.equal(rows().length, 3);
  filter("delete").click();
  assert.deepEqual(
    rows().map((row) => row.querySelector(".at-main").textContent),
    ["prize.example"],
  );
  filter("").click();
  assert.equal(rows().length, 3);
});

test("without rules, the page says what a rule is", () => {
  Object.assign(app.state, { rules: [], sweeps: [], builtins: [] });
  page.renderList();
  assert.ok(list.querySelector(".empty"));
});

test("a removed rule leaves the list at once", () => {
  vi.useFakeTimers();
  button(rowOf("news@shop.example"), "Remove").click();
  page.renderList();
  assert.equal(rows().length, 2);
  assert.deepEqual(app.queue[0].step.forget, { rule: 1 });
  vi.useRealTimers();
});

test("a new rule keeps the sender and the pattern with each action", () => {
  newRule();
  assert.equal(save().disabled, true, "an empty form cannot be saved");
  type(fields()[0], "nobody@y.example");
  for (const value of ["archive", "spam", "delete", "keep"]) {
    act(value);
    assert.deepEqual(
      fields().map((field) => field.value),
      ["nobody@y.example", "**"],
      value,
    );
    assert.equal(save().disabled, false, value);
  }
  act("group");
  assert.equal(fields()[0].value, "nobody@y.example");
});

test("a known sender offers its patterns, and one click takes one", async () => {
  app.state.rows = [
    group(GROUP.PATTERNS, { 1: 4 }, { pattern: "order * sent", holes: [{ kind: "number", examples: ["5"] }] }),
    group(GROUP.PATTERNS, { 1: 2 }, { key: "b", sender: "other@y.example", pattern: "hello" }),
  ];
  newRule();
  type(fields()[0], "News@shop.example");
  assert.equal(read.querySelectorAll(".pats .pick").length, 1);
  read.querySelector(".pats .pick").click();
  assert.equal(fields()[1].value, "order * sent");
  await vi.waitFor(() => assert.match(read.querySelector(".count").textContent, /3/));
  save().click();
  await vi.waitFor(() => assert.equal(sent.length, 1));
  const [[path, request]] = sent;
  assert.equal(path, "rule/edit");
  assert.deepEqual([request.ID, request.Pattern, request.Action], [0, "order * sent", "archive"]);
});

test("a pattern that the server refuses cannot be saved", async () => {
  server["rule/edit/preview"] = () => {
    throw new Error("no connection");
  };
  button(rowOf("news@shop.example"), "Edit").click();
  await vi.waitFor(() => assert.equal(save().disabled, true));
  assert.notEqual(read.querySelector(".count").textContent, "");
});

test("a button puts a changing part into the pattern", () => {
  button(rowOf("news@shop.example"), "Edit").click();
  const [pattern] = fields();
  assert.equal(pattern.value, "order *");
  pattern.setSelectionRange(5, 5);
  read.querySelectorAll(".puts button")[2].click();
  assert.equal(pattern.value, "order ** *");
  assert.equal(app.maker.text, "order ** *");
});

test("an edit with the same type changes the rule", async () => {
  button(rowOf("news@shop.example"), "Edit").click();
  act("group");
  assert.equal(read.querySelectorAll(".select").length, 1);
  save().click();
  await vi.waitFor(() => assert.equal(sent.length, 1));
  assert.equal(sent[0][0], "rule/edit");
  assert.deepEqual([sent[0][1].ID, sent[0][1].Action], [1, "group:HR"]);
  await vi.waitFor(() => assert.equal(app.maker, null, "the form closes"));
});

test("a rule can wait some days before it archives", async () => {
  button(rowOf("news@shop.example"), "Edit").click();
  app.maker.days = 14; // the choice in the list
  save().click();
  await vi.waitFor(() => assert.equal(sent[0]?.[1].Action, "after:14"));
  app.state.rules = [{ ...patternRule, action: "after:14" }];
  page.renderList();
  assert.match(rowOf("news@shop.example").textContent, /14 days/);
  button(rowOf("news@shop.example"), "Edit").click();
  assert.deepEqual([app.maker.act, app.maker.days], ["archive", 14]);
});

test("the clock of an open group makes a rule for later", async () => {
  server["rule/make"] = (request) => {
    sent.push(request);
    return { archived: 0 };
  };
  list.replaceChildren(...rowTools(group(GROUP.PATTERNS, { 1: 2 }, { pattern: "order *" }), true));
  button(list, "Archive after").click();
  [...document.querySelectorAll("[role=menuitem]")].find((item) => item.textContent.includes("14 days")).click();
  await vi.waitFor(() => assert.deepEqual([sent[0]?.Pattern, sent[0]?.Days], ["order *", 14]));
});

// One step for the server, so a failed save does not lose the old rule.
test("an edit with another type swaps the rules in one step", async () => {
  button(rowOf("news@shop.example"), "Edit").click();
  act("delete");
  save().click();
  await vi.waitFor(() => assert.equal(sent.length, 1));
  const [[path, { Old, Sweep }]] = sent;
  assert.equal(path, "rule/swap");
  assert.deepEqual([Old, Sweep.ID, Sweep.Name, Sweep.Pattern], ["r1", 0, "news@shop.example", "order *"]);
});

test("words of a protected group: add more in one go, and remove one", async () => {
  built = "built";
  page.renderList();
  const line = () => list.querySelector('[data-rule="Bank"]');
  line().querySelector("button.cut").click();
  line().querySelector(".tokens .plus").click();
  const input = () => line().querySelector(".adder input");
  server.builtin = (request) => {
    sent.push(request);
    Object.assign(
      app.state.builtins.find((rule) => rule.name === request.Name),
      { also: request.also },
    );
    return {};
  };
  type(input(), " credit union ");
  input().dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
  await vi.waitFor(() => assert.equal(input().value, ""));
  await vi.waitFor(() => assert.equal(document.activeElement, input(), "the next word can follow"));
  assert.deepEqual(sent[0].also, ["mybank.example", "credit union"]);
  input().dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  assert.equal(input(), null);
  button(line(), "Remove mybank.example").click();
  await vi.waitFor(() => assert.deepEqual(sent[1]?.also, ["credit union"]));
});

test("a long list of words is folded until the user wants all", () => {
  built = "built";
  app.builtinEdit = "Security";
  app.state.builtins[0].terms = { subject: Array.from({ length: 30 }, (_, i) => `word${i}`) };
  page.renderList();
  const terms = () => list.querySelectorAll('[data-rule="Security"] .term').length;
  assert.equal(terms(), 16);
  list.querySelector(".terms .plus").click();
  assert.equal(terms(), 30);
});

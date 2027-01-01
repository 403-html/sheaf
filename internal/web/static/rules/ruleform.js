// The form for one rule. It draws the values of app.maker, and newrule.js knows what they mean.
import { DAYS, same } from "../base/format.js";
import { num, tr } from "../base/l10n.js";
import { avatar, choice, el, icon, iconBtn, pattern, select } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { kindName, targetsOf } from "../core/groups.js";
import { wait } from "../core/queue.js";
import { archived, deleted, spammed } from "../core/run.js";
import { $, app, page, sum } from "../core/state.js";
import { become, countRule, filled, saveRule } from "./newrule.js";

const OFFERS = 8; // patterns or senders to pick from

const shut = () => {
  app.maker = null;
  page.renderRead();
  page.renderList();
};
const done = (result) => {
  shut();
  if (result.archived) return archived(result);
  if (result.spam) return spammed(result);
  return result.deleted ? deleted(result) : tr("saved");
};
const field = (label, ...kids) => el("div", { class: "lab" }, label, ...kids);
const pick = (isOn, onclick, ...kids) =>
  el("button", { type: "button", class: "pick pat", "aria-pressed": String(isOn), onclick }, ...kids);

export function renderRule() {
  const form = new RuleForm(app.maker);
  $("#read").replaceChildren(
    el(
      "div",
      { class: "bar" },
      el("h1", { class: "cut" }, tr(app.maker.edit ? "rule-edit" : "rule-new")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), shut),
    ),
    form.view(),
  );
}
class RuleForm {
  constructor(maker) {
    this.maker = maker;
    this.saveBtn = wait(
      el("button", { type: "button", class: "btn", onclick: () => saveRule(maker, done) }, tr("save")),
    );
    this.saveBtn.disabled ||= !filled(maker);
    this.pats = el("div", { class: "pats" });
    this.drawPats();
  }
  set(change, focus) {
    Object.assign(this.maker, change);
    renderRule();
    countRule();
    if (focus) document.querySelector(`#read [data-value="${focus}"]`)?.focus();
  }
  view() {
    const fields = { rule: () => this.ruleFields(), delete: () => this.sweepFields(), group: () => this.groupFields() };
    return el(
      "div",
      { class: "scroll maker" },
      this.action(),
      fields[this.maker.does](),
      el("div", { class: "count num" }),
      el("div", { class: "opt" }, this.saveBtn),
    );
  }
  action() {
    const { maker } = this;
    const actions = [
      ["archive", tr("archive")],
      ["spam", tr("spam-always")],
      ["delete", tr("sweep")],
      ["keep", tr("keep-always")],
      ["group", tr("change-group")],
    ];
    const now = maker.does === "rule" ? maker.act : maker.does;
    return field(
      tr("col-action"),
      choice(tr("col-action"), now, actions, (value) => this.set(become(maker, value), value)),
    );
  }
  ruleFields() {
    const { act, edit } = this.maker;
    return [
      this.who(),
      this.words(),
      act === "archive" && this.when(),
      act === "group" ? this.groups(["Patterns", "Suspicious"]) : this.where(),
      el("div", { class: "dim" }, tr(edit ? "rule-edit-note" : "rule-safe")),
    ];
  }
  sweepFields() {
    const { maker } = this;
    const fields = [
      ["sender", tr("sweep-sender")],
      ["domain", tr("sweep-domain")],
      ["name", tr("sweep-name")],
    ];
    const hints = { sender: "win@prize.example", domain: "prize.example", name: "Prize Team" };
    return [
      maker.field !== "any" &&
        field(
          tr("col-sender"),
          choice(tr("col-sender"), maker.field, fields, (value) => this.set({ field: value }, value)),
          this.input(tr("col-sender"), "value", { placeholder: hints[maker.field] }),
        ),
      this.words(),
      this.where(),
      el("div", { class: "dim" }, tr("sweep-note")),
    ];
  }
  groupFields() {
    const hint = ["People", "Suspicious"].includes(this.maker.group) ? "rule-hint-sender" : "rule-hint-any";
    return [
      field(tr("col-for"), this.input(tr("col-for"), "value", { placeholder: tr(hint) })),
      this.groups(["Patterns"]),
    ];
  }
  input(label, key, props, after = () => {}) {
    const box = el("input", {
      class: "field",
      autocomplete: "off",
      spellcheck: "false",
      "aria-label": label,
      ...props,
      oninput: () => {
        this.maker[key] = box.value;
        after();
        this.saveBtn.disabled = !filled(this.maker);
        countRule();
      },
    });
    box.value = this.maker[key];
    return box;
  }
  // The patterns that the app found for this sender. One click takes one.
  drawPats() {
    const sender = this.maker.sender.trim().toLowerCase();
    this.pats.replaceChildren(
      ...app.state.rows
        .filter((row) => row.group === GROUP.PATTERNS && row.sender === sender && sum(row.counts))
        .slice(0, OFFERS)
        .map((row) =>
          pick(
            this.maker.text === row.pattern,
            () => this.set({ text: row.pattern }),
            el("span", { class: "cut" }, pattern(row.pattern, row.holes)),
            el("span", { class: "dim num" }, num(sum(row.counts))),
          ),
        ),
    );
  }
  who() {
    const { maker } = this;
    if (same(maker)) return field(tr("col-for"), el("div", { class: "who" }, maker.sender));
    const senders = app.state.rows
      .filter((row) => row.group !== GROUP.SPAM && row.sender.includes("@"))
      .map((row) => row.sender);
    const props = { list: "senders", placeholder: "news@shop.example" };
    const offer = (sender) =>
      pick(maker.sender === sender, () => this.set({ sender }), el("span", { class: "cut" }, sender));
    return field(
      tr("col-sender"),
      this.input(tr("col-sender"), "sender", props, () => this.drawPats()),
      el(
        "datalist",
        { id: "senders" },
        [...new Set(senders)].sort().map((sender) => el("option", { value: sender })),
      ),
      maker.known && [
        el("div", {}, tr("rule-one-only")),
        el("div", { class: "pats" }, maker.known.slice(0, OFFERS).map(offer)),
      ],
    );
  }
  // The saved form of a pattern as text, and below it how the app reads it.
  words() {
    const { maker } = this;
    const box = this.input(tr("col-pattern"), "text", {}, () => this.drawPats());
    box.classList.add("mono");
    const put = (word) => {
      const before = box.value.slice(0, box.selectionStart).trimEnd();
      const after = box.value.slice(box.selectionEnd).trimStart();
      box.value = `${before} ${word} ${after}`.trim();
      maker.text = box.value;
      box.focus();
      countRule();
    };
    const holes = { "?": "hole-word", "*": "hole-value", "**": "hole-text" };
    return field(
      tr("col-pattern"),
      box,
      el("div", { class: "seen" }),
      el(
        "div",
        { class: "puts" },
        tr("pattern-put"),
        Object.entries(holes).map(([word, label]) =>
          el(
            "button",
            { type: "button", class: "plus", onclick: () => put(word) },
            icon("plus"),
            tr(label),
            el("code", {}, word),
          ),
        ),
      ),
      maker.does === "rule" && this.pats,
    );
  }
  when() {
    const { maker } = this;
    const days = [...new Set([...DAYS, maker.days])].filter(Boolean).sort((first, second) => first - second);
    return field(
      tr("rule-when"),
      select({
        label: tr("rule-when"),
        value: maker.days,
        options: [
          { value: 0, text: tr("rule-at-once") },
          ...days.map((day) => ({ value: day, text: tr("after-days", { n: day }) })),
        ],
        onchange: (value) => {
          maker.days = Number(value);
          countRule();
        },
      }),
    );
  }
  where() {
    if (app.state.accounts.length < 2) return null;
    return field(
      tr("account"),
      select({
        label: tr("account"),
        value: this.maker.account,
        options: [
          { value: 0, text: tr("all") },
          ...app.state.accounts.map(({ id, name }) => ({ value: id, text: name, mark: avatar(name, name) })),
        ],
        onchange: (value) => {
          this.maker.account = value;
          countRule();
        },
      }),
    );
  }
  groups(skip) {
    const now = this.maker.group;
    const off = app.state.builtins.filter((rule) => rule.off).map((rule) => rule.name);
    return field(
      tr("group"),
      select({
        label: tr("group"),
        value: now,
        options: targetsOf()
          .filter((target) => !skip.includes(target) && (target === now || !off.includes(target)))
          .map((target) => ({ value: target, text: kindName(target) })),
        onchange: (value) => this.set({ group: value }),
      }),
    );
  }
}

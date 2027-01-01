import { DAYS, same } from "../base/format.js";
import { num, srv, tr } from "../base/l10n.js";
import { avatar, choice, el, icon, iconBtn, pattern, select } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "../core/api.js";
import { guarded, kindName, targetsOf } from "../core/groups.js";
import { beside } from "../core/panes.js";
import { wait, working } from "../core/queue.js";
import { archived, deleted, run, spammed } from "../core/run.js";
import { $, app, page, sum } from "../core/state.js";

const OFFERS = 8; // patterns or senders to pick from

// One form for new and edited rules. "rule" is a rule for a pattern, with the action in "act".
export async function newRule(start = {}) {
  beside();
  app.current = null;
  app.maker = {
    rule: true,
    does: "rule",
    act: "archive",
    days: 0,
    account: app.account,
    sender: "",
    text: "**",
    field: "sender",
    value: "",
    group: "Bank",
    was: start,
    ...start,
  };
  $("#read").dataset.stamp = "";
  page.renderRead();
  page.renderList();
  countRule();
}
const wiped = (maker) => ({
  ID: same(maker) ? maker.id : 0,
  Field: maker.field,
  Sender: maker.field === "domain" ? "x@" + maker.value.replace(/^@/, "") : maker.value,
  Name: maker.value,
  Subject: "",
  Pattern: maker.text,
  Typed: true,
  Account: maker.account,
});
const actionOf = ({ act, days, group }) => {
  if (act === "group") return "group:" + group;
  return act === "archive" && days ? "after:" + days : act;
};
const changed = (maker) => ({
  ID: same(maker) ? maker.id : 0,
  Sender: maker.sender,
  Account: maker.account,
  Pattern: maker.text,
  Action: actionOf(maker),
});
let countAt = 0;
// An empty form is not a mistake yet, so it shows no error.
const filled = (maker) =>
  maker.does === "rule" ? maker.sender.includes("@") : maker.field === "any" || maker.value.trim().length > 2;
async function countRule() {
  const maker = app.maker;
  const id = ++countAt;
  let row = null;
  let bad = "";
  if (filled(maker) && maker.does !== "group")
    try {
      row =
        maker.does === "rule"
          ? await api("rule/edit/preview", changed(maker))
          : await api("sweep/preview", wiped(maker));
    } catch (error) {
      bad = srv(error.message);
    }
  if (app.maker !== maker || id !== countAt) return;
  const seen = row?.pattern ?? row?.words?.join(" ");
  const says = { archive: "rule-now", spam: "rule-to-spam", delete: "rule-now-spam" }[
    maker.does === "rule" ? maker.act : maker.does
  ];
  maker.bad = !!bad;
  document.querySelector("#read .seen")?.replaceChildren(seen ? pattern(seen) : "");
  document.querySelector("#read .count")?.replaceChildren(bad || (row && says ? tr(says, { n: row.count }) : ""));
  document.querySelector("#read .opt .btn")?.toggleAttribute("disabled", maker.bad || !filled(maker) || working);
}
// The addresses of a domain that wrote, the one with the most mail first.
const sendersAt = (domain) => {
  const numbers = {};
  for (const row of app.state.rows) {
    const host = row.sender.split("@")[1] ?? "";
    if (row.group !== GROUP.SPAM && domain && (host === domain || host.endsWith("." + domain)))
      numbers[row.sender] = (numbers[row.sender] ?? 0) + sum(row.counts);
  }
  return Object.keys(numbers).sort((first, second) => numbers[second] - numbers[first]);
};
// The protected group that mail of this address or domain is in now.
const kindOf = (from) =>
  app.state.rows
    .find(
      (row) =>
        row.group === GROUP.PROTECTED &&
        from &&
        (row.sender === from || row.sender.endsWith("@" + from) || row.sender.endsWith("." + from)),
    )
    ?.reasons.find((reason) => guarded().includes(reason));
// Another action keeps the sender and the subject. The old values come back if the user returns to the first type.
function become(maker, value) {
  const from = (maker.does === "rule" ? maker.sender : maker.value).trim().replace(/^@/, "");
  const one = maker.does === "rule" || maker.field === "sender" ? from.includes("@") : false;
  const site = !one && maker.field === "domain";
  // A group can take a whole domain or a word, but a pattern belongs to one sender.
  const wide = value === "delete" || (value === "group" && (!maker.edit || !one));
  const does = wide ? value : "rule";
  const act = does === "rule" ? { act: value } : {};
  if (does === maker.does)
    return {
      ...act,
      ...(value === "group" && { group: kindOf(from) ?? "HR" }),
      ...(value !== "archive" && !maker.edit && { by: "sender" }),
    };
  if (maker.edit && does === maker.was.does) return { ...maker.was, does, ...act };
  const known = site ? sendersAt(from) : [];
  const group = value === "group" && { group: kindOf(from) ?? "HR" };
  return {
    does,
    ...act,
    ...group,
    ...(does === "rule"
      ? { sender: one ? from : (known[0] ?? ""), known: known.length > 1 ? known : null }
      : {
          value: from || maker.value,
          field:
            maker.does === "rule" ||
            !["sender", "domain", ...(does === "delete" ? ["name", "any"] : [])].includes(maker.field)
              ? "sender"
              : maker.field,
        }),
  };
}
export function renderRule() {
  const maker = app.maker;
  const set = (change, focus) => {
    Object.assign(maker, change);
    renderRule();
    countRule();
    if (focus) document.querySelector(`#read [data-value="${focus}"]`)?.focus();
  };
  const shut = () => {
    app.maker = null;
    page.renderRead();
    page.renderList();
  };
  const field = (label, ...kids) => el("div", { class: "lab" }, label, ...kids);
  const done = (row) => {
    shut();
    if (row.archived) return archived(row);
    if (row.spam) return spammed(row);
    return row.deleted ? deleted(row) : tr("saved");
  };
  const save = async () => {
    if (maker.edit && !same(maker))
      return run(
        "rule/swap",
        {
          Old: { rule: "r", delete: "s" }[maker.was.does] + maker.id,
          ...{
            rule: { Rule: changed(maker) },
            delete: { Sweep: wiped(maker) },
            group: { Group: maker.group, Word: maker.value.trim() },
          }[maker.does],
        },
        done,
      );
    if (maker.does === "rule") return run("rule/edit", changed(maker), done);
    if (maker.does === "delete") return run("sweep/make", wiped(maker), done);
    const rule = app.state.builtins.find((one) => one.name === maker.group);
    return run(
      "builtin",
      {
        Name: rule.name,
        off: rule.off,
        auto: rule.auto,
        also: [...rule.also, maker.value.trim()],
        except: rule.except,
      },
      done,
    );
  };
  const btn = wait(el("button", { type: "button", class: "btn", onclick: save }, tr("save")));
  const text = (label, key, props, after = () => {}) => {
    const i = el("input", {
      class: "field",
      autocomplete: "off",
      spellcheck: "false",
      "aria-label": label,
      ...props,
      oninput: (event) => {
        maker[key] = event.target.value;
        after();
        btn.disabled = !filled(maker);
        countRule();
      },
    });
    i.value = maker[key];
    return i;
  };
  const off = new Set(app.state.builtins.filter((rule) => rule.off).map((rule) => rule.name));
  const where = () =>
    app.state.accounts.length > 1 &&
    field(
      tr("account"),
      select({
        label: tr("account"),
        value: maker.account,
        options: [
          { value: 0, text: tr("all") },
          ...app.state.accounts.map((account) => ({
            value: account.id,
            text: account.name,
            mark: avatar(account.name, account.name),
          })),
        ],
        onchange: (value) => {
          maker.account = value;
          countRule();
        },
      }),
    );
  const pick = (isOn, onclick, ...kids) =>
    el("button", { type: "button", class: "pick pat", "aria-pressed": String(isOn), onclick }, ...kids);
  // The patterns that the app found for this sender. One click takes one.
  const pats = el("div", { class: "pats" });
  const drawPats = () => {
    const sender = maker.sender.trim().toLowerCase();
    pats.replaceChildren(
      ...app.state.rows
        .filter((row) => row.group === GROUP.PATTERNS && row.sender === sender && sum(row.counts))
        .slice(0, OFFERS)
        .map((row) =>
          pick(
            maker.text === row.pattern,
            () => set({ text: row.pattern }),
            el("span", { class: "cut" }, pattern(row.pattern, row.holes)),
            el("span", { class: "dim num" }, num(sum(row.counts))),
          ),
        ),
    );
  };
  drawPats();
  const who = () => {
    if (same(maker)) return field(tr("col-for"), el("div", { class: "who" }, maker.sender));
    const senders = [
      ...new Set(
        app.state.rows.filter((row) => row.group !== GROUP.SPAM && row.sender.includes("@")).map((row) => row.sender),
      ),
    ].sort();
    return field(
      tr("col-sender"),
      text(tr("col-sender"), "sender", { list: "senders", placeholder: "news@shop.example" }, drawPats),
      el(
        "datalist",
        { id: "senders" },
        senders.map((sender) => el("option", { value: sender })),
      ),
      maker.known && [
        el("div", {}, tr("rule-one-only")),
        el(
          "div",
          { class: "pats" },
          maker.known
            .slice(0, OFFERS)
            .map((sender) =>
              pick(maker.sender === sender, () => set({ sender: sender }), el("span", { class: "cut" }, sender)),
            ),
        ),
      ],
    );
  };
  // The saved form of a pattern as text, and below it how the app reads it.
  const words = () => {
    const i = text(tr("col-pattern"), "text", {}, drawPats);
    i.classList.add("mono");
    const put = (word) => {
      const cursor = i.selectionStart;
      const end = i.selectionEnd;
      i.value = (i.value.slice(0, cursor).trimEnd() + ` ${word} ` + i.value.slice(end).trimStart()).trim();
      maker.text = i.value;
      i.focus();
      countRule();
    };
    return field(
      tr("col-pattern"),
      i,
      el("div", { class: "seen" }),
      el(
        "div",
        { class: "puts" },
        tr("pattern-put"),
        [
          ["?", "hole-word"],
          ["*", "hole-value"],
          ["**", "hole-text"],
        ].map(([word, label]) =>
          el(
            "button",
            { type: "button", class: "plus", onclick: () => put(word) },
            icon("plus"),
            tr(label),
            el("code", {}, word),
          ),
        ),
      ),
      maker.does === "rule" && pats,
    );
  };
  const groups = (skip) =>
    field(
      tr("group"),
      select({
        label: tr("group"),
        value: maker.group,
        options: targetsOf()
          .filter((target) => !skip.includes(target) && (target === maker.group || !off.has(target)))
          .map((target) => ({ value: target, text: kindName(target) })),
        onchange: (value) => set({ group: value }),
      }),
    );
  $("#read").replaceChildren(
    el(
      "div",
      { class: "bar" },
      el("h1", { class: "cut" }, tr(maker.edit ? "rule-edit" : "rule-new")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), shut),
    ),
    el(
      "div",
      { class: "scroll maker" },
      field(
        tr("col-action"),
        choice(
          tr("col-action"),
          maker.does === "rule" ? maker.act : maker.does,
          [
            ["archive", tr("archive")],
            ["spam", tr("spam-always")],
            ["delete", tr("sweep")],
            ["keep", tr("keep-always")],
            ["group", tr("change-group")],
          ],
          (value) => set(become(maker, value), value),
        ),
      ),
      maker.does === "rule" && [
        who(),
        words(),
        maker.act === "archive" &&
          field(
            tr("rule-when"),
            select({
              label: tr("rule-when"),
              value: maker.days,
              options: [
                { value: 0, text: tr("rule-at-once") },
                ...[...new Set([...DAYS, maker.days])]
                  .filter(Boolean)
                  .sort((first, second) => first - second)
                  .map((days) => ({ value: days, text: tr("after-days", { n: days }) })),
              ],
              onchange: (value) => {
                maker.days = Number(value);
                countRule();
              },
            }),
          ),
        maker.act === "group" ? groups(["Patterns", "Suspicious"]) : where(),
        el("div", { class: "dim" }, tr(maker.edit ? "rule-edit-note" : "rule-safe")),
      ],
      maker.does === "delete" && [
        maker.field !== "any" &&
          field(
            tr("col-sender"),
            choice(
              tr("col-sender"),
              maker.field,
              [
                ["sender", tr("sweep-sender")],
                ["domain", tr("sweep-domain")],
                ["name", tr("sweep-name")],
              ],
              (value) => set({ field: value }, value),
            ),
            text(tr("col-sender"), "value", {
              placeholder: { sender: "win@prize.example", domain: "prize.example", name: "Prize Team" }[maker.field],
            }),
          ),
        words(),
        where(),
        el("div", { class: "dim" }, tr("sweep-note")),
      ],
      maker.does === "group" && [
        field(
          tr("col-for"),
          text(tr("col-for"), "value", {
            placeholder: tr(["People", "Suspicious"].includes(maker.group) ? "rule-hint-sender" : "rule-hint-any"),
          }),
        ),
        groups(["Patterns"]),
      ],
      el("div", { class: "count num" }),
      el("div", { class: "opt" }, btn),
    ),
  );
  btn.disabled ||= !filled(maker);
}

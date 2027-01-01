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
const wiped = (m) => ({
  ID: same(m) ? m.id : 0,
  Field: m.field,
  Sender: m.field === "domain" ? "x@" + m.value.replace(/^@/, "") : m.value,
  Name: m.value,
  Subject: "",
  Pattern: m.text,
  Typed: true,
  Account: m.account,
});
const changed = (m) => ({
  ID: same(m) ? m.id : 0,
  Sender: m.sender,
  Account: m.account,
  Pattern: m.text,
  Action:
    m.act === "archive" ? (m.days ? "after:" + m.days : "archive") : m.act === "group" ? "group:" + m.group : m.act,
});
let countAt = 0;
// An empty form is not a mistake yet, so it shows no error.
const filled = (m) => (m.does === "rule" ? m.sender.includes("@") : m.field === "any" || m.value.trim().length > 2);
async function countRule() {
  const m = app.maker;
  const id = ++countAt;
  let v = null;
  let bad = "";
  if (filled(m) && m.does !== "group")
    try {
      v = m.does === "rule" ? await api("rule/edit/preview", changed(m)) : await api("sweep/preview", wiped(m));
    } catch (e) {
      bad = srv(e.message);
    }
  if (app.maker !== m || id !== countAt) return;
  const seen = v?.pattern ?? v?.words?.join(" ");
  const says = { archive: "rule-now", spam: "rule-to-spam", delete: "rule-now-spam" }[
    m.does === "rule" ? m.act : m.does
  ];
  m.bad = !!bad;
  document.querySelector("#read .seen")?.replaceChildren(seen ? pattern(seen) : "");
  document.querySelector("#read .count")?.replaceChildren(bad || (v && says ? tr(says, { n: v.count }) : ""));
  document.querySelector("#read .opt .btn")?.toggleAttribute("disabled", m.bad || !filled(m) || working);
}
// The addresses of a domain that wrote, the one with the most mail first.
const sendersAt = (domain) => {
  const n = {};
  for (const r of app.state.rows) {
    const at = r.sender.split("@")[1] ?? "";
    if (r.group !== GROUP.SPAM && domain && (at === domain || at.endsWith("." + domain)))
      n[r.sender] = (n[r.sender] ?? 0) + sum(r.counts);
  }
  return Object.keys(n).sort((x, y) => n[y] - n[x]);
};
// The protected group that mail of this address or domain is in now.
const kindOf = (from) =>
  app.state.rows
    .find(
      (r) =>
        r.group === GROUP.PROTECTED &&
        from &&
        (r.sender === from || r.sender.endsWith("@" + from) || r.sender.endsWith("." + from)),
    )
    ?.reasons.find((x) => guarded().includes(x));
// Another action keeps the sender and the subject. The old values come back if the user returns to the first type.
function become(m, v) {
  const from = (m.does === "rule" ? m.sender : m.value).trim().replace(/^@/, "");
  const one = m.does === "rule" || m.field === "sender" ? from.includes("@") : false;
  const site = !one && m.field === "domain";
  // A group can take a whole domain or a word, but a pattern belongs to one sender.
  const does = v === "delete" ? v : v === "group" && (!m.edit || !one) ? "group" : "rule";
  const act = does === "rule" ? { act: v } : {};
  if (does === m.does)
    return {
      ...act,
      ...(v === "group" && { group: kindOf(from) ?? "HR" }),
      ...(v !== "archive" && !m.edit && { by: "sender" }),
    };
  if (m.edit && does === m.was.does) return { ...m.was, does, ...act };
  const known = site ? sendersAt(from) : [];
  const group = v === "group" && { group: kindOf(from) ?? "HR" };
  return {
    does,
    ...act,
    ...group,
    ...(does === "rule"
      ? { sender: one ? from : (known[0] ?? ""), known: known.length > 1 ? known : null }
      : {
          value: from || m.value,
          field:
            m.does === "rule" || !["sender", "domain", ...(does === "delete" ? ["name", "any"] : [])].includes(m.field)
              ? "sender"
              : m.field,
        }),
  };
}
export function renderRule() {
  const m = app.maker;
  const set = (change, focus) => {
    Object.assign(m, change);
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
  const done = (r) => {
    shut();
    return r.archived ? archived(r) : r.spam ? spammed(r) : r.deleted ? deleted(r) : tr("saved");
  };
  const save = async () => {
    if (m.edit && !same(m))
      return run(
        "rule/swap",
        {
          Old: { rule: "r", delete: "s" }[m.was.does] + m.id,
          ...{
            rule: { Rule: changed(m) },
            delete: { Sweep: wiped(m) },
            group: { Group: m.group, Word: m.value.trim() },
          }[m.does],
        },
        done,
      );
    if (m.does === "rule") return run("rule/edit", changed(m), done);
    if (m.does === "delete") return run("sweep/make", wiped(m), done);
    const b = app.state.builtins.find((x) => x.name === m.group);
    return run(
      "builtin",
      { Name: b.name, off: b.off, auto: b.auto, also: [...b.also, m.value.trim()], except: b.except },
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
      oninput: (e) => {
        m[key] = e.target.value;
        after();
        btn.disabled = !filled(m);
        countRule();
      },
    });
    i.value = m[key];
    return i;
  };
  const off = new Set(app.state.builtins.filter((b) => b.off).map((b) => b.name));
  const where = () =>
    app.state.accounts.length > 1 &&
    field(
      tr("account"),
      select({
        label: tr("account"),
        value: m.account,
        options: [
          { value: 0, text: tr("all") },
          ...app.state.accounts.map((a) => ({ value: a.id, text: a.name, mark: avatar(a.name, a.name) })),
        ],
        onchange: (v) => {
          m.account = v;
          countRule();
        },
      }),
    );
  const pick = (on, run, ...kids) =>
    el("button", { type: "button", class: "pick pat", "aria-pressed": String(on), onclick: run }, ...kids);
  // The patterns that the app found for this sender. One click takes one.
  const pats = el("div", { class: "pats" });
  const drawPats = () => {
    const s = m.sender.trim().toLowerCase();
    pats.replaceChildren(
      ...app.state.rows
        .filter((r) => r.group === GROUP.PATTERNS && r.sender === s && sum(r.counts))
        .slice(0, 8)
        .map((r) =>
          pick(
            m.text === r.pattern,
            () => set({ text: r.pattern }),
            el("span", { class: "cut" }, pattern(r.pattern, r.holes)),
            el("span", { class: "dim num" }, num(sum(r.counts))),
          ),
        ),
    );
  };
  drawPats();
  const who = () => {
    if (same(m)) return field(tr("col-for"), el("div", { class: "who" }, m.sender));
    const senders = [
      ...new Set(app.state.rows.filter((r) => r.group !== GROUP.SPAM && r.sender.includes("@")).map((r) => r.sender)),
    ].sort();
    return field(
      tr("col-sender"),
      text(tr("col-sender"), "sender", { list: "senders", placeholder: "news@shop.example" }, drawPats),
      el(
        "datalist",
        { id: "senders" },
        senders.map((s) => el("option", { value: s })),
      ),
      m.known && [
        el("div", {}, tr("rule-one-only")),
        el(
          "div",
          { class: "pats" },
          m.known
            .slice(0, 8)
            .map((s) => pick(m.sender === s, () => set({ sender: s }), el("span", { class: "cut" }, s))),
        ),
      ],
    );
  };
  // The saved form of a pattern as text, and below it how the app reads it.
  const words = () => {
    const i = text(tr("col-pattern"), "text", {}, drawPats);
    i.classList.add("mono");
    const put = (w) => {
      const at = i.selectionStart;
      const end = i.selectionEnd;
      i.value = (i.value.slice(0, at).trimEnd() + ` ${w} ` + i.value.slice(end).trimStart()).trim();
      m.text = i.value;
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
        ].map(([w, t]) =>
          el(
            "button",
            { type: "button", class: "plus", onclick: () => put(w) },
            icon("plus"),
            tr(t),
            el("code", {}, w),
          ),
        ),
      ),
      m.does === "rule" && pats,
    );
  };
  const groups = (skip) =>
    field(
      tr("group"),
      select({
        label: tr("group"),
        value: m.group,
        options: targetsOf()
          .filter((t) => !skip.includes(t) && (t === m.group || !off.has(t)))
          .map((t) => ({ value: t, text: kindName(t) })),
        onchange: (v) => set({ group: v }),
      }),
    );
  $("#read").replaceChildren(
    el(
      "div",
      { class: "bar" },
      el("h1", { class: "cut" }, tr(m.edit ? "rule-edit" : "rule-new")),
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
          m.does === "rule" ? m.act : m.does,
          [
            ["archive", tr("archive")],
            ["spam", tr("spam-always")],
            ["delete", tr("sweep")],
            ["keep", tr("keep-always")],
            ["group", tr("change-group")],
          ],
          (v) => set(become(m, v), v),
        ),
      ),
      m.does === "rule" && [
        who(),
        words(),
        m.act === "archive" &&
          field(
            tr("rule-when"),
            select({
              label: tr("rule-when"),
              value: m.days,
              options: [
                { value: 0, text: tr("rule-at-once") },
                ...[...new Set([...DAYS, m.days])]
                  .filter(Boolean)
                  .sort((a, b) => a - b)
                  .map((n) => ({ value: n, text: tr("after-days", { n }) })),
              ],
              onchange: (v) => {
                m.days = Number(v);
                countRule();
              },
            }),
          ),
        m.act === "group" ? groups(["Patterns", "Suspicious"]) : where(),
        el("div", { class: "dim" }, tr(m.edit ? "rule-edit-note" : "rule-safe")),
      ],
      m.does === "delete" && [
        m.field !== "any" &&
          field(
            tr("col-sender"),
            choice(
              tr("col-sender"),
              m.field,
              [
                ["sender", tr("sweep-sender")],
                ["domain", tr("sweep-domain")],
                ["name", tr("sweep-name")],
              ],
              (v) => set({ field: v }, v),
            ),
            text(tr("col-sender"), "value", {
              placeholder: { sender: "win@prize.example", domain: "prize.example", name: "Prize Team" }[m.field],
            }),
          ),
        words(),
        where(),
        el("div", { class: "dim" }, tr("sweep-note")),
      ],
      m.does === "group" && [
        field(
          tr("col-for"),
          text(tr("col-for"), "value", {
            placeholder: tr(["People", "Suspicious"].includes(m.group) ? "rule-hint-sender" : "rule-hint-any"),
          }),
        ),
        groups(["Patterns"]),
      ],
      el("div", { class: "count num" }),
      el("div", { class: "opt" }, btn),
    ),
  );
  btn.disabled ||= !filled(m);
}

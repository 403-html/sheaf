import { num, srv, tr } from "../base/l10n.js";
import { choice, el, hole, icon, iconBtn, toast, toggle } from "../base/ui.js";
import { api } from "../core/api.js";
import { draft, made } from "../core/decide.js";
import { working } from "../core/queue.js";
import { archived, deleted, run, spammed } from "../core/run.js";
import { $, app, page } from "../core/state.js";
import { renderRule } from "./newrule.js";

async function preview() {
  const m = app.maker;
  const pat = made();
  renderMaker();
  try {
    const p = m.spam
      ? await api("sweep/preview", draft(m))
      : await api("pattern/preview", { Sender: m.sender, Pattern: pat || "?", Account: app.account });
    if (app.maker === m && made() === pat) {
      m.found = p;
      renderMaker();
    }
  } catch (e) {
    toast(srv(e.message), { bad: true });
  }
}
export function renderMaker() {
  if (app.maker.rule) return renderRule();
  if ("box" in app.maker) return page.renderAccount();
  const m = app.maker;
  const at = document.activeElement?.dataset?.word;
  const set = (f) => () => {
    f();
    preview();
  };
  const save = (action) =>
    run("pattern/make", { Sender: m.sender, Pattern: made(), Action: action, Account: app.account }, (r) => {
      app.maker = null;
      page.renderRead();
      page.renderList();
      return action === "archive" ? archived(r) : action === "spam" && r.spam ? spammed(r) : tr("saved");
    });
  const wipe = () =>
    run("sweep/make", draft(m), (r) => {
      app.maker = null;
      page.renderRead();
      page.renderList();
      return deleted(r);
    });
  const domain = m.sender.split("@")[1];
  const fields = [
    domain && ["sender", tr("sweep-sender")],
    domain && ["domain", tr("sweep-domain")],
    m.name && ["name", tr("sweep-name")],
    m.words.length && ["any", tr("sweep-any")],
  ].filter(Boolean);
  // "Any sender" needs at least one word of the subject.
  const who = (v) => {
    m.field = v;
    if (v === "any" && m.any.every(Boolean)) {
      m.any = m.words.map(() => false);
      m.rest = false;
    }
    preview();
    document.querySelector(`#read [data-value="${v}"]`)?.focus();
  };
  const all = m.rest && m.any.every((x, i) => x || m.words[i] === "*");
  $("#read").replaceChildren(
    el(
      "div",
      { class: "bar" },
      el("h1", { class: "cut" }, tr(m.spam ? "sweep" : "make-pattern")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), () => {
        app.maker = null;
        page.renderRead();
        page.renderList();
      }),
    ),
    el(
      "div",
      { class: "scroll maker" },
      m.spam && el("div", {}, choice(tr("col-sender"), m.field, fields, who)),
      el("div", { class: "dim cut" }, !m.spam ? m.sender : m.found.value || tr("sweep-any")),
      el(
        "div",
        { class: "words" },
        m.words.map((w, i) =>
          el(
            "button",
            {
              type: "button",
              "data-word": i,
              class: "word" + (m.any[i] || w === "*" ? " any" : ""),
              disabled: w === "*",
              "aria-pressed": String(m.any[i] || w === "*"),
              onclick: set(() => {
                m.any[i] = !m.any[i];
              }),
            },
            w === "*"
              ? hole(
                  m.holes[m.words.slice(0, i).filter((x) => x === "*").length].kind,
                  m.holes[m.words.slice(0, i).filter((x) => x === "*").length].examples,
                )
              : m.any[i]
                ? hole("word", [w])
                : w,
          ),
        ),
        m.rest && el("span", { class: "word any" }, hole("text")),
      ),
      el("div", { class: "dim" }, tr("make-click")),
      el(
        "div",
        { class: "opt" },
        toggle(
          m.rest,
          tr("make-end"),
          (v) => {
            m.rest = v;
            preview();
          },
          { "data-word": "rest" },
        ),
        tr("make-end"),
      ),
      !(m.spam && m.field === "any") &&
        el(
          "div",
          { class: "opt" },
          toggle(
            all,
            tr(m.spam ? "sweep-all" : "make-all"),
            (v) => {
              m.rest = v;
              m.any = m.words.map(() => v);
              preview();
            },
            { "data-word": "all" },
          ),
          tr(m.spam ? "sweep-all" : "make-all"),
        ),
      el("div", {}, tr("make-count", { n: m.found.count, total: m.found.total })),
      m.found.examples.map((x) => el("div", { class: "cut dim" }, x)),
      m.spam && el("div", { class: "dim" }, tr("sweep-note")),
      !m.spam &&
        m.rest &&
        m.found.count < m.found.total &&
        el(
          "div",
          { class: "note" },
          icon("protected"),
          el(
            "div",
            {},
            tr("make-stays", { n: m.found.total - m.found.count }),
            m.found.stay.map((x) => el("div", { class: "cut" }, x)),
            m.found.spam > m.found.count && el("div", {}, tr("make-spam-all", { n: m.found.spam })),
          ),
        ),
      m.spam
        ? el(
            "div",
            { class: "opt" },
            el(
              "button",
              { type: "button", class: "btn", disabled: !m.found.count || working, onclick: wipe },
              tr("sweep"),
            ),
          )
        : el(
            "div",
            { class: "opt" },
            el(
              "button",
              { type: "button", class: "btn", disabled: !m.found.count || working, onclick: () => save("archive") },
              tr("archive-always"),
            ),
            el(
              "button",
              { type: "button", class: "btn quiet", disabled: !m.found.count, onclick: () => save("keep") },
              tr("keep-always"),
            ),
            el(
              "button",
              { type: "button", class: "btn quiet", disabled: !m.found.spam, onclick: () => save("spam") },
              tr("spam-always"),
              m.found.spam > m.found.count && el("span", { class: "num" }, " ", num(m.found.spam)),
            ),
          ),
    ),
  );
  if (at) document.querySelector(`#read [data-word="${at}"]`)?.focus();
}
export function close() {
  app.current = null;
  page.renderRead();
}

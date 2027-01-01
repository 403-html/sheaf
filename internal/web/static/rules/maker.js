import { num, srv, tr } from "../base/l10n.js";
import { choice, el, hole, icon, iconBtn, toast, toggle } from "../base/ui.js";
import { api } from "../core/api.js";
import { draft, made } from "../core/decide.js";
import { working } from "../core/queue.js";
import { archived, deleted, run, spammed } from "../core/run.js";
import { $, app, page } from "../core/state.js";
import { renderRule } from "./newrule.js";

async function preview() {
  const mail = app.maker;
  const pat = made();
  renderMaker();
  try {
    const found = mail.spam
      ? await api("sweep/preview", draft(mail))
      : await api("pattern/preview", { Sender: mail.sender, Pattern: pat || "?", Account: app.account });
    if (app.maker === mail && made() === pat) {
      mail.found = found;
      renderMaker();
    }
  } catch (error) {
    toast(srv(error.message), { bad: true });
  }
}
export function renderMaker() {
  if (app.maker.rule) return renderRule();
  if ("box" in app.maker) return page.renderAccount();
  const mail = app.maker;
  const word = document.activeElement?.dataset?.word;
  const set = (change) => () => {
    change();
    preview();
  };
  const save = (action) =>
    run("pattern/make", { Sender: mail.sender, Pattern: made(), Action: action, Account: app.account }, (row) => {
      app.maker = null;
      page.renderRead();
      page.renderList();
      if (action === "archive") return archived(row);
      return action === "spam" && row.spam ? spammed(row) : tr("saved");
    });
  const wipe = () =>
    run("sweep/make", draft(mail), (row) => {
      app.maker = null;
      page.renderRead();
      page.renderList();
      return deleted(row);
    });
  const domain = mail.sender.split("@")[1];
  const fields = [
    domain && ["sender", tr("sweep-sender")],
    domain && ["domain", tr("sweep-domain")],
    mail.name && ["name", tr("sweep-name")],
    mail.words.length && ["any", tr("sweep-any")],
  ].filter(Boolean);
  // "Any sender" needs at least one word of the subject.
  const who = (value) => {
    mail.field = value;
    if (value === "any" && mail.any.every(Boolean)) {
      mail.any = mail.words.map(() => false);
      mail.rest = false;
    }
    preview();
    document.querySelector(`#read [data-value="${value}"]`)?.focus();
  };
  const all = mail.rest && mail.any.every((isAny, i) => isAny || mail.words[i] === "*");
  $("#read").replaceChildren(
    el(
      "div",
      { class: "bar" },
      el("h1", { class: "cut" }, tr(mail.spam ? "sweep" : "make-pattern")),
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
      mail.spam && el("div", {}, choice(tr("col-sender"), mail.field, fields, who)),
      el("div", { class: "dim cut" }, !mail.spam ? mail.sender : mail.found.value || tr("sweep-any")),
      el(
        "div",
        { class: "words" },
        mail.words.map((text, i) =>
          el(
            "button",
            {
              type: "button",
              "data-word": i,
              class: "word" + (mail.any[i] || text === "*" ? " any" : ""),
              disabled: text === "*",
              "aria-pressed": String(mail.any[i] || text === "*"),
              onclick: set(() => {
                mail.any[i] = !mail.any[i];
              }),
            },
            text === "*"
              ? hole(
                  mail.holes[mail.words.slice(0, i).filter((before) => before === "*").length].kind,
                  mail.holes[mail.words.slice(0, i).filter((before) => before === "*").length].examples,
                )
              : mail.any[i]
                ? hole("word", [text])
                : text,
          ),
        ),
        mail.rest && el("span", { class: "word any" }, hole("text")),
      ),
      el("div", { class: "dim" }, tr("make-click")),
      el(
        "div",
        { class: "opt" },
        toggle(
          mail.rest,
          tr("make-end"),
          (value) => {
            mail.rest = value;
            preview();
          },
          { "data-word": "rest" },
        ),
        tr("make-end"),
      ),
      !(mail.spam && mail.field === "any") &&
        el(
          "div",
          { class: "opt" },
          toggle(
            all,
            tr(mail.spam ? "sweep-all" : "make-all"),
            (value) => {
              mail.rest = value;
              mail.any = mail.words.map(() => value);
              preview();
            },
            { "data-word": "all" },
          ),
          tr(mail.spam ? "sweep-all" : "make-all"),
        ),
      el("div", {}, tr("make-count", { n: mail.found.count, total: mail.found.total })),
      mail.found.examples.map((example) => el("div", { class: "cut dim" }, example)),
      mail.spam && el("div", { class: "dim" }, tr("sweep-note")),
      !mail.spam &&
        mail.rest &&
        mail.found.count < mail.found.total &&
        el(
          "div",
          { class: "note" },
          icon("protected"),
          el(
            "div",
            {},
            tr("make-stays", { n: mail.found.total - mail.found.count }),
            mail.found.stay.map((example) => el("div", { class: "cut" }, example)),
            mail.found.spam > mail.found.count && el("div", {}, tr("make-spam-all", { n: mail.found.spam })),
          ),
        ),
      mail.spam
        ? el(
            "div",
            { class: "opt" },
            el(
              "button",
              { type: "button", class: "btn", disabled: !mail.found.count || working, onclick: wipe },
              tr("sweep"),
            ),
          )
        : el(
            "div",
            { class: "opt" },
            el(
              "button",
              { type: "button", class: "btn", disabled: !mail.found.count || working, onclick: () => save("archive") },
              tr("archive-always"),
            ),
            el(
              "button",
              { type: "button", class: "btn quiet", disabled: !mail.found.count, onclick: () => save("keep") },
              tr("keep-always"),
            ),
            el(
              "button",
              { type: "button", class: "btn quiet", disabled: !mail.found.spam, onclick: () => save("spam") },
              tr("spam-always"),
              mail.found.spam > mail.found.count && el("span", { class: "num" }, " ", num(mail.found.spam)),
            ),
          ),
    ),
  );
  if (word) document.querySelector(`#read [data-word="${word}"]`)?.focus();
}
export function close() {
  app.current = null;
  page.renderRead();
}

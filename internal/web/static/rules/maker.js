import { num, srv, tr } from "../base/l10n.js";
import { choice, el, hole, icon, iconBtn, toast, toggle } from "../base/ui.js";
import { api } from "../core/api.js";
import { draft, made } from "../core/decide.js";
import { working } from "../core/queue.js";
import { archived, deleted, run, spammed } from "../core/run.js";
import { $, app, page } from "../core/state.js";
import { renderRule } from "./ruleform.js";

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
const shut = () => {
  app.maker = null;
  page.renderRead();
  page.renderList();
};
export function renderMaker() {
  const mail = app.maker;
  if (mail.rule) return renderRule();
  if ("box" in mail) return page.renderAccount();
  const word = document.activeElement?.dataset?.word;
  $("#read").replaceChildren(
    el(
      "div",
      { class: "bar" },
      el("h1", { class: "cut" }, tr(mail.spam ? "sweep" : "make-pattern")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), shut),
    ),
    el("div", { class: "scroll maker" }, whoView(mail), wordsView(mail), switches(mail), foundView(mail), acts(mail)),
  );
  if (word) document.querySelector(`#read [data-word="${word}"]`)?.focus();
}
function whoView(mail) {
  if (!mail.spam) return el("div", { class: "dim cut" }, mail.sender);
  const hasDomain = !!mail.sender.split("@")[1];
  const fields = [
    hasDomain && ["sender", tr("sweep-sender")],
    hasDomain && ["domain", tr("sweep-domain")],
    mail.name && ["name", tr("sweep-name")],
    mail.words.length && ["any", tr("sweep-any")],
  ].filter(Boolean);
  // "Any sender" needs at least one word of the subject.
  const pick = (value) => {
    mail.field = value;
    if (value === "any" && mail.any.every(Boolean)) {
      mail.any = mail.words.map(() => false);
      mail.rest = false;
    }
    preview();
    document.querySelector(`#read [data-value="${value}"]`)?.focus();
  };
  return [
    el("div", {}, choice(tr("col-sender"), mail.field, fields, pick)),
    el("div", { class: "dim cut" }, mail.found.value || tr("sweep-any")),
  ];
}
// One click on a word makes it a changing part.
const wordsView = (mail) => [
  el(
    "div",
    { class: "words" },
    mail.words.map((text, i) => wordBtn(mail, text, i)),
    mail.rest && el("span", { class: "word any" }, hole("text")),
  ),
  el("div", { class: "dim" }, tr("make-click")),
];
function wordBtn(mail, text, i) {
  const isFixed = text === "*"; // the app knows that this part changes
  const isAny = isFixed || mail.any[i];
  return el(
    "button",
    {
      type: "button",
      "data-word": i,
      class: "word" + (isAny ? " any" : ""),
      disabled: isFixed,
      "aria-pressed": String(isAny),
      onclick: () => {
        mail.any[i] = !mail.any[i];
        preview();
      },
    },
    isAny ? wordHole(mail, text, i) : text,
  );
}
function wordHole(mail, text, i) {
  if (text !== "*") return hole("word", [text]);
  const { kind, examples } = mail.holes[mail.words.slice(0, i).filter((before) => before === "*").length];
  return hole(kind, examples);
}
function switches(mail) {
  const isAll = mail.rest && mail.any.every((isAny, i) => isAny || mail.words[i] === "*");
  const line = (isOn, text, word, change) =>
    el(
      "div",
      { class: "opt" },
      toggle(
        isOn,
        text,
        (value) => {
          change(value);
          preview();
        },
        { "data-word": word },
      ),
      text,
    );
  return [
    line(mail.rest, tr("make-end"), "rest", (value) => {
      mail.rest = value;
    }),
    !(mail.spam && mail.field === "any") &&
      line(isAll, tr(mail.spam ? "sweep-all" : "make-all"), "all", (value) => {
        mail.rest = value;
        mail.any = mail.words.map(() => value);
      }),
  ];
}
function foundView({ spam, rest, found }) {
  return [
    el("div", {}, tr("make-count", { n: found.count, total: found.total })),
    found.examples.map((example) => el("div", { class: "cut dim" }, example)),
    spam && el("div", { class: "dim" }, tr("sweep-note")),
    !spam &&
      rest &&
      found.count < found.total &&
      el(
        "div",
        { class: "note" },
        icon("protected"),
        el(
          "div",
          {},
          tr("make-stays", { n: found.total - found.count }),
          found.stay.map((example) => el("div", { class: "cut" }, example)),
          found.spam > found.count && el("div", {}, tr("make-spam-all", { n: found.spam })),
        ),
      ),
  ];
}
function acts(mail) {
  const { count, spam } = mail.found;
  const btn = (look, isOff, onclick, ...kids) =>
    el("button", { type: "button", class: look, disabled: isOff, onclick }, ...kids);
  if (mail.spam)
    return el(
      "div",
      { class: "opt" },
      btn("btn", !count || working, () => wipe(mail), tr("sweep")),
    );
  const more = spam > count && el("span", { class: "num" }, " ", num(spam));
  return el(
    "div",
    { class: "opt" },
    btn("btn", !count || working, () => save(mail, "archive"), tr("archive-always")),
    btn("btn quiet", !count, () => save(mail, "keep"), tr("keep-always")),
    btn("btn quiet", !spam, () => save(mail, "spam"), tr("spam-always"), more),
  );
}
const save = (mail, action) =>
  run("pattern/make", { Sender: mail.sender, Pattern: made(), Action: action, Account: app.account }, (result) => {
    shut();
    if (action === "archive") return archived(result);
    return action === "spam" && result.spam ? spammed(result) : tr("saved");
  });
const wipe = (mail) =>
  run("sweep/make", draft(mail), (result) => {
    shut();
    return deleted(result);
  });
export function close() {
  app.current = null;
  page.renderRead();
}

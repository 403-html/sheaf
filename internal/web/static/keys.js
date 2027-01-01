// The keys of the keyboard. "?" shows all of them.
import { tr } from "./base/l10n.js";
import { el, iconBtn } from "./base/ui.js";
import { GROUP } from "./base/values.js";
import { saveDraft, send } from "./compose/compose.js";
import { archive, toSpam, trash } from "./core/decide.js";
import { unsafeMail } from "./core/links.js";
import { showPage } from "./core/load.js";
import { flag, nextStar } from "./core/marks.js";
import { searchBox, seeking } from "./core/route.js";
import { $, app, chosen, page, selected } from "./core/state.js";
import { hintBox, hintDone } from "./frame/hints.js";
import { printMail } from "./reader/mailhead.js";

addEventListener("keydown", (event) => {
  const isDialog = !!document.querySelector("dialog.box");
  const act = withCtrl(event, isDialog);
  if (act) {
    event.preventDefault();
    return act();
  }
  if (isDialog) return;
  if (event.key === "Escape") return escape(event);
  if ($("#keys") || event.ctrlKey || event.metaKey || event.altKey) return;
  if (event.target.matches("input:not(.tick), textarea")) return;
  const run = { ...placeKeys(), ...mailKeys(), "?": showKeys }[event.key];
  if (!run) return;
  event.preventDefault();
  run();
});
// Ctrl or Cmd with Enter sends, with S saves the draft, and with P prints.
function withCtrl(event, isDialog) {
  if (!event.ctrlKey && !event.metaKey) return null;
  if (app.compose && event.key === "Enter") return send;
  if (app.compose && !event.shiftKey && !event.altKey && event.key.toLowerCase() === "s")
    return isDialog ? () => {} : saveDraft;
  return event.key === "p" && !isDialog && canPrint() ? printMail : null;
}
const canPrint = () => !app.compose?.alone && app.current?.body && !unsafeMail(app.current);
// Escape closes one thing: the hint, a form, the mail, the selection, then the search.
function escape(event) {
  if (!hintBox.hidden) return hintDone();
  if (app.compose && event.target.closest?.("#draft form")) return event.target.blur();
  if (app.maker && !app.compose?.alone) {
    app.maker = null;
    page.renderRead();
    return page.renderList();
  }
  if (app.compose && (!app.current || app.compose.alone)) return leaveDraft();
  if (!app.compose && event.target.id === "q") return leaveSearch(event.target);
  if (app.current) {
    page.close();
    return page.renderList();
  }
  leaveList();
}
function leaveList() {
  if (selected.size || chosen.size) {
    selected.clear();
    chosen.clear();
    page.renderList();
  } else if (app.query) {
    searchBox.value = "";
    page.search();
  }
}
async function leaveDraft() {
  if (!(await page.leaveCompose())) return;
  page.renderList();
  page.renderRead();
}
function leaveSearch(input) {
  input.value = "";
  app.query = app.seek = "";
  input.blur();
  showPage();
}
const placeKeys = () => ({
  "/": () => $("#q").focus(),
  j: () => step(1),
  k: () => step(-1),
  ".": () => page.scan(),
  c: () => page.write(),
  r: () => page.reply(false),
  a: () => page.reply(true),
  f: () => page.forward(),
  p: () => printMail(),
});
const isGroups = () => seeking() === "groups"; // no mails on the page, so no key acts on one
function step(direction) {
  const { items } = app.mails;
  if (!items.length || isGroups()) return;
  app.cursor = Math.max(0, Math.min(items.length - 1, app.cursor + direction));
  if (app.current) page.open(items[app.cursor]);
  else page.renderList();
  $("#list .table")?.show?.(app.cursor);
}
function mailKeys() {
  const mail = isGroups() && !app.current ? undefined : app.mails.items[app.cursor];
  const ids = selected.size ? [...selected] : [mail?.id].filter(Boolean);
  const isSpam = mail?.group === GROUP.SPAM;
  const canMove = ids.length > 0 && !isSpam && mail?.group !== GROUP.OTHER;
  return {
    o: () => mail && page.open(mail),
    x: () => mail && select(mail),
    e: () => canMove && archive(ids),
    "#": () => canMove && trash(ids),
    "!": () => canMove && toSpam(ids),
    s: () => mail && !isSpam && star(ids),
    u: () => mail && !isSpam && flag(ids, true, !mail.seen),
  };
}
function select(mail) {
  if (!selected.delete(mail.id)) selected.add(mail.id);
  page.renderList();
}
function star(ids) {
  const mails = app.mails.items.filter((mail) => ids.includes(mail.id));
  const next = mails.length ? nextStar(mails) : null;
  if (next !== null) flag(ids, false, next);
}
// All shortcuts on one sheet. "?" opens it.
const KEYS = [
  ["/", "search"],
  ["j", "key-next"],
  ["k", "key-prev"],
  ["o", "key-open"],
  ["Esc", "close"],
  ["x", "select"],
  ["s", "star"],
  ["u", "key-read"],
  ["e", "archive"],
  ["!", "group-spam"],
  ["#", "delete"],
  ["c", "write"],
  ["r", "reply"],
  ["a", "reply-all"],
  ["f", "forward"],
  ["p", "print"],
  ["Ctrl + S", "leave-save"],
  [".", "scan"],
  ["?", "shortcuts"],
];
export function showKeys() {
  if ($("#keys")) return;
  const dialog = el(
    "dialog",
    {
      id: "keys",
      "aria-label": tr("shortcuts"),
      onclose: () => dialog.remove(),
      onclick: (event) => {
        if (event.target === dialog) dialog.close();
      },
    },
    el(
      "div",
      { class: "bar" },
      el("h1", {}, tr("shortcuts")),
      el("span", { class: "grow" }),
      iconBtn("close", tr("close"), () => dialog.close()),
    ),
    el(
      "div",
      { class: "keys" },
      KEYS.map(([key, text]) => el("div", {}, el("kbd", {}, key), el("span", {}, tr(text)))),
    ),
  );
  document.body.append(dialog);
  dialog.showModal();
}

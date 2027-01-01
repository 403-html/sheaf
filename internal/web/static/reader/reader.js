import { GROUPS, size } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el, empty, icon, iconBtn, note, skeleton, toolLine } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { archive, decide, rowActions, sortBtns, sweepBtn, toInbox, toSpam, trash } from "../core/decide.js";
import { scroll } from "../core/frames.js";
import { rowOf } from "../core/groups.js";
import { unsafeMail } from "../core/links.js";
import { look } from "../core/look.js";
import { flag, starBtn } from "../core/marks.js";
import { arrange } from "../core/panes.js";
import { folder, isMine, roleIn } from "../core/route.js";
import { $, app, page } from "../core/state.js";
import { unsubBtn } from "../core/unsub.js";
import { listed, why } from "../core/why.js";
import { detailsView, factsView, links, printMail, senderView } from "./mailhead.js";
import { open, threadView } from "./open.js";

const WAITING_ROWS = 4;

export function renderRead() {
  const pane = $("#read");
  const mail = app.current;
  if (mail) app.maker = null;
  drawDraft();
  arrange();
  if (app.maker) {
    if (pane.dataset.stamp === "maker") return;
    pane.dataset.stamp = "maker";
    return page.renderMaker();
  }
  if (!mail) return pane.replaceChildren();
  const view = viewOf(mail);
  const stamp = [mail.id, view.kind, app.images, mail.flagged, mail.seen, mail.group, app.state.rev, look().stars];
  if (pane.dataset.stamp === stamp.join() && pane.firstChild) return; // keeps the scroll position
  pane.dataset.stamp = stamp.join();
  pane.replaceChildren(toolBar(view), head(view), body(view));
}
function drawDraft() {
  const pane = $("#draft");
  if (!app.compose) return pane.replaceChildren();
  if (pane.dataset.stamp === "compose") return;
  pane.dataset.stamp = "compose";
  pane.replaceChildren(...page.composeView());
  page.showSave();
}
function kindOf(mail) {
  if (mail.error) return "error";
  if (!mail.body) return "wait";
  return mail.body.html ? "html" : "text";
}
const viewOf = (mail) => ({
  mail,
  row: rowOf(mail.key),
  content: mail.body,
  isUnsafe: unsafeMail(mail),
  isInbox: mail.group !== GROUP.SPAM && mail.group !== GROUP.OTHER,
  box: mail.group === GROUP.OTHER && folder(),
  kind: kindOf(mail),
});
// The same order everywhere: answer, state, sort, move. Delete is always last.
// Without space for all, answer and move stay the longest.
function toolBar(view) {
  const [answer, mark, sort, move] = [answerTools, markTools, sortTools, moveTools].map((toolsOf) =>
    [toolsOf(view)].flat(Infinity),
  );
  const leaving = [sort.toReversed(), mark.toReversed(), answer.toReversed(), move];
  return el(
    "div",
    { class: "bar tools" },
    toolLine([answer, mark, sort, move], leaving),
    iconBtn("close", tr("close"), () => {
      page.close();
      page.renderList();
    }),
  );
}
const answerTools = ({ mail, content, isUnsafe }) =>
  content &&
  !isUnsafe && [
    isMine(mail) && iconBtn("copy", tr("send-similar"), page.similar),
    iconBtn("reply", tr("reply"), () => page.reply(false)),
    content.to.length + content.cc.length > 1 && iconBtn("replyall", tr("reply-all"), () => page.reply(true)),
    iconBtn("forward", tr("forward"), page.forward),
  ];
function markTools({ mail, content, isUnsafe }) {
  const unread = () => {
    page.close();
    flag([mail.id], true, false);
  };
  const images = () => {
    app.images = !app.images;
    renderRead();
  };
  return [
    mail.group !== GROUP.SPAM && [starBtn([mail], true), iconBtn("unread", tr("mark-unread"), unread)],
    content?.html && !isUnsafe && iconBtn("images", tr("load-images"), images, app.images ? "lit" : ""),
    content && !isUnsafe && iconBtn("print", tr("print"), printMail),
  ];
}
function sortTools({ mail, row, isInbox }) {
  const { group } = mail;
  const showGroup = () => {
    location.hash = encodeURIComponent("key/" + mail.key);
  };
  return [
    row && GROUPS[group] && group !== GROUP.SINGLE && iconBtn(GROUPS[group], tr("show-group"), showGroup),
    group === GROUP.PEOPLE &&
      !row?.mine &&
      iconBtn("bot", tr("not-person"), (event) => decide(row, "automated", event.target)),
    group === GROUP.SUSPICIOUS &&
      row &&
      iconBtn("ok", tr("sender-ok"), (event) => decide(row, "checked", event.target)),
    isInbox && sortBtns({ sender: mail.addr, subject: mail.subject, group, why: row?.reasons, pat: row?.pattern }),
    group === GROUP.PATTERNS && row && rowActions(row, ["always", "later", "keep"]),
  ];
}
function leaveBtn({ mail, content }) {
  const link = mail.unsub ?? content?.unsub;
  return link && !content?.bad.length && unsubBtn(mail.id, link, mail.name || mail.addr);
}
function moveTools(view) {
  const { mail, box, isInbox } = view;
  const { group } = mail;
  const isSpam = group === GROUP.SPAM;
  const isAway = group === GROUP.OTHER && !["sent", "drafts"].includes(roleIn(box, mail.account));
  return [
    leaveBtn(view),
    (isSpam || isAway) && iconBtn("toinbox", tr(isSpam ? "not-spam" : "move-to-inbox"), () => toInbox([mail.id])),
    isSpam && sweepBtn(mail.addr, mail.name, mail.subject),
    isInbox && group !== GROUP.SUSPICIOUS && iconBtn("archive", tr("archive"), () => archive([mail.id])),
    isInbox && group !== GROUP.PROTECTED && iconBtn("spam", tr("group-spam"), () => toSpam([mail.id])),
    group !== GROUP.OTHER && iconBtn("remove", tr("delete"), () => trash([mail.id])),
  ];
}
const head = (view) =>
  el(
    "div",
    { class: "head" },
    el("h2", {}, view.mail.subject || tr("no-subject")),
    senderView(view.mail, view.content),
    factsView(view.mail, view.row, view.box),
    view.content && detailsView(view.mail, view.content, view.box),
    notes(view),
    threadView(view.mail),
    view.content?.files.length > 0 && filesView(view),
  );
function notes({ mail, row, content, isUnsafe }) {
  return [
    content?.away.length > 0 &&
      note("reply", tr("answers-away", { list: content.away.join(", ") }), isUnsafe ? "warn" : ""),
    row?.reasons.length > 0 && groupNote(mail, row),
    content?.bad.length > 0 && note("suspicious", tr("site-bad", listed(content.bad)), "warn"),
    content?.odd.length > 0 && note("suspicious", tr("site-odd", listed(content.odd))),
    mail.warn && note("suspicious", srv(mail.warn), "warn"),
  ];
}
function groupNote(mail, row) {
  if (mail.group === GROUP.SPAM && row.good) return note("ok", why(row), "good");
  if (mail.group === GROUP.PROTECTED) return note("protected", why(row));
  return [GROUP.SUSPICIOUS, GROUP.SPAM].includes(mail.group) && note("suspicious", why(row), "warn");
}
const filesView = ({ mail, content, isUnsafe }) =>
  el(
    "div",
    { class: "files" },
    content.files.map((file, i) => {
      const inner = [
        icon("file"),
        el("span", { class: "cut" }, file.name),
        el("span", { class: "dim num" }, size(file.size)),
      ];
      return isUnsafe
        ? el("span", { class: "file dim" }, inner)
        : el("a", { class: "file", href: `api/mail/${mail.id}/file/${i}`, download: file.name }, inner);
    }),
  );
function body({ mail, kind, content, isUnsafe }) {
  if (kind === "error")
    return empty("suspicious", tr("blank-read"), srv(mail.error), [tr("try-again"), () => open(mail)]);
  if (kind === "wait") return skeleton(WAITING_ROWS);
  if (kind === "text") return scroll(el("div", { class: "text" }, isUnsafe ? content.text : links(content.text, mail)));
  return el("iframe", {
    title: tr("mail-content"),
    sandbox: isUnsafe ? "" : "allow-popups allow-popups-to-escape-sandbox",
    src: `api/mail/${mail.id}/html${app.images ? "?images" : ""}`,
  });
}

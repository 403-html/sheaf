import { when } from "../base/format.js";
import { num, srv, tr } from "../base/l10n.js";
import { avatar, chip, el, icon, iconBtn, parts, pattern, skeleton, table, tick, toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { archive, rowTools, toInbox, toSpam, trash } from "../core/decide.js";
import { scroll } from "../core/frames.js";
import { cameNow } from "../core/fresh.js";
import { accName, canSpam, groupName, roleName, rowOf } from "../core/groups.js";
import { firstScan } from "../core/load.js";
import { flag, starBtn } from "../core/marks.js";
import { TOOL, widthOf } from "../core/move.js";
import { arrange } from "../core/panes.js";
import { readBtn } from "../core/read.js";
import {
  folder,
  glow,
  hits,
  looking,
  nearNote,
  parse,
  roleIn,
  seekTabs,
  seeking,
  shown,
  showsMails,
  viewOf,
} from "../core/route.js";
import { dataTable, sortOf } from "../core/sorting.js";
import { $, app, page, selected } from "../core/state.js";
import { nothing } from "./blank.js";
import { MEASURED, groupList, groupTable, picked } from "./tables.js";
import { unsubList } from "./unsubscribe.js";

const WAITING_ROWS = 3;

export function render() {
  page.visit();
  page.renderSide();
  page.renderTop();
  renderList();
  page.renderRead();
  app.dragged?.mark();
}
export function renderList() {
  const list = $("#list");
  const focus = document.activeElement;
  const held = focus?.closest?.(".grip")?.closest(".unit")?.dataset;
  const restore = keepPlace();
  arrange();
  list.replaceChildren(...content());
  restore();
  if (focus !== document.activeElement && list.contains(focus)) focus.focus({ preventScroll: true });
  if (held) page.focusGrip(held.unit, held.id);
}
// The new list starts at the same place as the old one.
function keepPlace() {
  const top = $("#list .scroll")?.scrollTop ?? 0;
  const place = $("#list .table")?.place?.();
  return () => {
    const view = $("#list .scroll");
    const grid = $("#list .table");
    grid?.fit?.();
    if (grid?.goto && place !== undefined) grid.goto(place);
    else if (view) view.scrollTop = top;
  };
}
function content() {
  const { kind, arg } = parse();
  const pages = { settings: page.settings, rules: page.rules, unsub: unsubList, log: page.log };
  if (!app.state.accounts.length && kind !== "settings") return page.settings("accounts");
  if (pages[kind]) return pages[kind](arg);
  if (!showsMails()) return groupList(Number(arg));
  if (seeking() === "groups") return foundGroups();
  return mailList(viewNow(kind, arg));
}
const foundGroups = () => [
  picked(app.mails.wait ? [] : hits()) ?? el("div", { class: "bar" }, seekTabs(), looking()),
  ...nearNote(),
  scroll(app.mails.wait ? skeleton() : groupTable(0, hits())),
];
// What the list shows: one group, a folder, or a part of the inbox.
function viewNow(kind, arg) {
  const row = kind === "key" ? rowOf(arg) : null;
  const box = folder();
  const isLive = !!box && !box.local; // it comes straight from the mail server
  const role = roleIn(box);
  const isSpam = (row?.group ?? (kind === "g" ? Number(arg) : 0)) === GROUP.SPAM;
  const isAway = isLive && !["sent", "drafts"].includes(role);
  const view = { row, box, isLive, isSpam, isAway };
  return { ...view, title: titleOf(view, kind, arg, role) };
}
function titleOf({ row, box, isSpam }, kind, arg, role) {
  if (box) return roleName(role) || box.name;
  if (row) return row.name || shown(row);
  const titles = {
    unread: tr("unread"),
    starred: tr("starred"),
    g: (!app.query || isSpam) && groupName(arg),
    key: tr("group"),
  };
  return titles[kind] || tr("whole-inbox");
}
function selectAll() {
  const mails = app.mails.items;
  const box = tick(mails.length > 0 && selected.size === mails.length, tr("select-all"), (event) => {
    const had = selected.size > 0;
    selected.clear();
    if (event.target.checked && !had) mails.forEach((mail) => selected.add(mail.id));
    renderList();
  });
  box.indeterminate = selected.size > 0 && selected.size < mails.length;
  return box;
}
function goBack(row) {
  const sub = row.group === GROUP.PROTECTED ? "/" + row.reasons[0] : "";
  location.hash = app.cameFrom || encodeURIComponent(`g/${row.group}${sub}`);
}
function heading({ row, title }) {
  if (selected.size) return el("h1", { class: "num cut" }, tr("selected", { n: selected.size }));
  if (seeking()) return [seekTabs(), looking()];
  return el("h1", { class: "cut pat" }, row?.pattern ? pattern(row.pattern, row.holes) : title);
}
function mailList(view) {
  const all = selectAll();
  const head = el(
    "div",
    { class: "bar" },
    view.row && iconBtn("back", tr("back"), () => goBack(view.row)),
    heading(view),
    el("span", { class: "grow" }),
    selected.size ? selectedTools(view) : viewTools(view),
  );
  const body = scroll(mailBody(view, all));
  if (app.mails.items.length < app.mails.total)
    body.append(
      moreMails(body, () => {
        all.checked = selected.size === app.mails.items.length;
        all.indeterminate = selected.size > 0 && !all.checked;
      }),
    );
  return [head, ...nearNote(), body];
}
function mailBody(view, all) {
  if (app.mails.items.length) return mailTable(view, all);
  return app.mails.wait || firstScan() ? skeleton() : nothing();
}
const trashBtn = (ids) => iconBtn("remove", tr("delete"), () => trash(ids));
function selectedTools({ isSpam, isLive, isAway }) {
  const ids = [...selected];
  if (isSpam) return [iconBtn("toinbox", tr("not-spam"), () => toInbox(ids)), trashBtn(ids)];
  const mails = app.mails.items.filter((mail) => selected.has(mail.id));
  const isNew = mails.some((mail) => !mail.seen);
  const marks = [
    starBtn(mails),
    iconBtn(isNew ? "read" : "unread", tr(isNew ? "mark-read" : "mark-unread"), () => flag(ids, true, isNew)),
  ];
  if (isLive) return parts(marks, isAway && iconBtn("toinbox", tr("move-to-inbox"), () => toInbox(ids)));
  return parts(marks, [
    !mails.every((mail) => mail.group === GROUP.SUSPICIOUS) && iconBtn("archive", tr("archive"), () => archive(ids)),
    canSpam(mails) && iconBtn("spam", tr("group-spam"), () => toSpam(ids)),
    trashBtn(ids),
  ]);
}
// These tools act on the whole group, not on the found part.
function viewTools({ row, box, isLive, isSpam }) {
  const size = el("span", { class: "dim num" }, app.mails.wait || seeking() ? "" : num(app.mails.total));
  if (row && !app.query) return [size, rowTools(row, true)];
  const canRead = !isLive && !isSpam && !app.mails.near && seeking() !== "groups";
  return [size, canRead && app.mails.items.some((mail) => !mail.seen) && readBtn(viewOf(box))];
}
// The next mails load before the end comes into view. The button also works after a failed load.
function moreMails(body, grown) {
  const box = el("div", { class: "more" });
  const idle = () =>
    box.replaceChildren(
      el("button", { type: "button", class: "btn quiet", onclick: next }, tr("show-more")),
      el("span", { class: "dim num" }, tr("shown", { n: app.mails.items.length, total: app.mails.total })),
    );
  const watch = () =>
    requestAnimationFrame(() =>
      requestAnimationFrame(() => {
        if (!box.isConnected) return;
        app.pager?.disconnect();
        app.pager = new IntersectionObserver((entries) => entries.at(-1).isIntersecting && next(), {
          root: body,
          rootMargin: "1500px",
        });
        app.pager.observe(box);
      }),
    );
  async function next() {
    let ok = true;
    app.pager?.disconnect();
    box.replaceChildren(skeleton(WAITING_ROWS));
    try {
      await page.loadMails(true);
    } catch (error) {
      ok = false;
      toast(srv(error.message), { bad: true });
    }
    if (!box.isConnected) return;
    body.querySelector(".table").grow(app.mails.items);
    grown();
    if (app.mails.items.length >= app.mails.total) return box.remove();
    idle();
    if (ok) watch();
  }
  idle();
  watch();
  return box;
}
// Single shows the same actions as the lists of groups. Each row is one mail.
function singleTools(mail) {
  const row = rowOf(mail.key);
  return [
    ...(row ? rowTools(row).filter((button) => button.item.icon !== "archive") : []),
    iconBtn("archive", tr("archive"), () => archive([mail.id])),
    trashBtn([mail.id]),
  ];
}
const hoverTools = (mail) => [
  starBtn([mail], true),
  ![GROUP.SUSPICIOUS, GROUP.OTHER].includes(mail.group) && iconBtn("archive", tr("archive"), () => archive([mail.id])),
  mail.group !== GROUP.OTHER && trashBtn([mail.id]),
];
function warning(mail) {
  if (mail.group === GROUP.SUSPICIOUS || mail.warn) return icon("suspicious");
  return mail.group === GROUP.PROTECTED && icon("protected");
}
const tickCell = (mail) =>
  tick(selected.has(mail.id), tr("select"), (event) => {
    if (event.target.checked) selected.add(mail.id);
    else selected.delete(mail.id);
    renderList();
  });
const subjectCell = (mail) =>
  el(
    "button",
    {
      type: "button",
      class: "subj cut",
      onclick: (event) => {
        event.stopPropagation();
        page.open(mail);
      },
    },
    glow(mail.subject) || tr("no-subject"),
  );
const signCell = (mail) =>
  el(
    "span",
    { class: "end" },
    mail.hit && chip(tr("hit-" + mail.hit), "grey"),
    mail.flagged && icon("star", "starred"),
    warning(mail),
    mail.folder && mail.group !== GROUP.SPAM && chip(mail.folder.split(/[/.]/).pop(), "grey"),
    !app.account &&
      (mail.group !== GROUP.OTHER || folder()?.role) &&
      app.state.accounts.length > 1 &&
      chip(accName(mail.account), "grey"),
  );
// The server sorts mail, because the page holds only a part. Other folders have a fixed order.
function mailTable({ title, isSpam, isLive }, all) {
  const { kind, arg } = parse();
  const isSingle = kind === "g" && arg === String(GROUP.SINGLE) && !app.query;
  const props = {
    label: title,
    long: true,
    rows: app.mails.items,
    onrow: (mail) => page.open(mail),
    onmenu: page.mailMenu,
    cls: (mail, i) =>
      `mail${mail.seen ? "" : " new"}${selected.has(mail.id) ? " sel" : ""}${i === app.cursor ? " at" : ""}`,
    cols: [
      { at: "lead", w: "18px", text: all, cell: tickCell },
      { at: "lead", w: "34px", cell: (mail) => avatar(mail.name, mail.addr) },
      {
        at: "main",
        w: "minmax(90px, 180px)",
        key: "from",
        text: tr("col-from"),
        up: true,
        cell: (mail) => el("span", { class: "from cut" }, glow(mail.name || shown(mail)) || tr("no-sender")),
      },
      { at: "sub", key: "subject", text: tr("col-subject"), up: true, cell: subjectCell },
      { w: "auto", cell: signCell },
      {
        at: "side",
        w: isSingle ? "60px" : "112px",
        right: true,
        key: "date",
        text: tr("col-date"),
        cell: (mail) => [
          el("span", { class: "when num" }, when(mail.date)),
          !isSingle && el("span", { class: "acts over" }, !isSpam && hoverTools(mail)),
        ],
      },
      isSingle && {
        at: "acts",
        w: Math.max(TOOL, ...app.mails.items.slice(0, MEASURED).map((mail) => widthOf(singleTools(mail)))) + "px",
        cell: (mail) => el("div", { class: "acts" }, singleTools(mail)),
      },
    ].filter(Boolean),
  };
  const order = sortOf("mail");
  if (kind === "key" && order.key === "date" && !order.asc && !app.query) {
    props.above = cameNow;
    props.done = (mail) => mail.seen;
  }
  return isLive ? table(props) : dataTable("mail", props);
}

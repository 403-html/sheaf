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
  const { kind, arg } = parse();
  const list = $("#list");
  const focus = document.activeElement;
  const held = focus?.closest?.(".grip")?.closest(".unit")?.dataset;
  const top = $("#list .scroll")?.scrollTop ?? 0;
  const place = $("#list .table")?.place?.();
  arrange();
  if (!app.state.accounts.length && kind !== "settings") list.replaceChildren(...page.settings("accounts"));
  else if (kind === "settings") list.replaceChildren(...page.settings(arg));
  else if (kind === "rules") list.replaceChildren(...page.rules(arg));
  else if (kind === "unsub") list.replaceChildren(...unsubList());
  else if (kind === "log") list.replaceChildren(...page.log());
  else if (!showsMails()) list.replaceChildren(...groupList(Number(arg)));
  else if (seeking() === "groups")
    list.replaceChildren(
      picked(app.mails.wait ? [] : hits()) ?? el("div", { class: "bar" }, seekTabs(), looking()),
      ...nearNote(),
      scroll(app.mails.wait ? skeleton() : groupTable(0, hits())),
    );
  else list.replaceChildren(...mailList(kind, arg));
  const view = $("#list .scroll");
  const grid = $("#list .table");
  grid?.fit?.();
  if (grid?.goto && place !== undefined) grid.goto(place);
  else if (view) view.scrollTop = top;
  if (focus !== document.activeElement && list.contains(focus)) focus.focus({ preventScroll: true });
  if (held) page.focusGrip(held.unit, held.id);
}
function mailList(kind, arg) {
  const row = kind === "key" ? rowOf(arg) : null;
  const box = folder();
  const live = box && !box.local;
  const role = roleIn(box);
  const spam = (row?.group ?? (kind === "g" ? Number(arg) : 0)) === GROUP.SPAM;
  const away = live && !["sent", "drafts"].includes(role);
  const title = box
    ? roleName(role) || box.name
    : row
      ? row.name || shown(row)
      : { unread: tr("unread"), starred: tr("starred"), g: (!app.query || spam) && groupName(arg), key: tr("group") }[
          kind
        ] || tr("whole-inbox");
  const ids = [...selected];
  const marked = app.mails.items.filter((mail) => selected.has(mail.id));
  const all = tick(app.mails.items.length > 0 && ids.length === app.mails.items.length, tr("select-all"), (event) => {
    const some = selected.size > 0;
    selected.clear();
    if (event.target.checked && !some) app.mails.items.forEach((mail) => selected.add(mail.id));
    renderList();
  });
  all.indeterminate = ids.length > 0 && ids.length < app.mails.items.length;
  const head = el(
    "div",
    { class: "bar" },
    row &&
      iconBtn("back", tr("back"), () => {
        location.hash =
          app.cameFrom ||
          encodeURIComponent(`g/${row.group}` + (row.group === GROUP.PROTECTED ? "/" + row.reasons[0] : ""));
      }),
    ids.length
      ? el("h1", { class: "num cut" }, tr("selected", { n: ids.length }))
      : seeking()
        ? [seekTabs(), looking()]
        : el("h1", { class: "cut pat" }, row?.pattern ? pattern(row.pattern, row.holes) : title),
    el("span", { class: "grow" }),
    ids.length
      ? spam
        ? [iconBtn("toinbox", tr("not-spam"), () => toInbox(ids)), iconBtn("remove", tr("delete"), () => trash(ids))]
        : [
            parts(
              [
                starBtn(marked),
                marked.some((mail) => !mail.seen)
                  ? iconBtn("read", tr("mark-read"), () => flag(ids, true, true))
                  : iconBtn("unread", tr("mark-unread"), () => flag(ids, true, false)),
              ],
              live
                ? away && iconBtn("toinbox", tr("move-to-inbox"), () => toInbox(ids))
                : [
                    !marked.every((mail) => mail.group === GROUP.SUSPICIOUS) &&
                      iconBtn("archive", tr("archive"), () => archive(ids)),
                    canSpam(marked) && iconBtn("spam", tr("group-spam"), () => toSpam(ids)),
                    iconBtn("remove", tr("delete"), () => trash(ids)),
                  ],
            ),
          ]
      : [
          el("span", { class: "dim num" }, app.mails.wait ? "" : seeking() ? "" : num(app.mails.total)),
          row && !app.query
            ? rowTools(row, true)
            : !live &&
              !spam &&
              !app.mails.near &&
              seeking() !== "groups" &&
              app.mails.items.some((mail) => !mail.seen) &&
              readBtn(viewOf(box)),
        ],
  ); // tools act on the whole group, not on the found part
  const body = scroll(
    app.mails.items.length ? mailTable(title, spam, live, all) : app.mails.wait || firstScan() ? skeleton() : nothing(),
  );
  if (app.mails.items.length < app.mails.total)
    body.append(
      moreMails(body, () => {
        all.checked = selected.size === app.mails.items.length;
        all.indeterminate = selected.size > 0 && !all.checked;
      }),
    );
  return [head, ...nearNote(), body];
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
// The server sorts mail, because the page holds only a part. Other folders have a fixed order.
function mailTable(label, spam, live, all) {
  const single = parse().kind === "g" && parse().arg === "5" && !app.query;
  // Single shows the same actions as the lists of groups. Each row is one mail.
  const tools = (mail) => {
    const row = rowOf(mail.key);
    return [
      ...(row ? rowTools(row).filter((button) => button.item.icon !== "archive") : []),
      iconBtn("archive", tr("archive"), () => archive([mail.id])),
      iconBtn("remove", tr("delete"), () => trash([mail.id])),
    ];
  };
  const mark = (mail) =>
    mail.group === GROUP.SUSPICIOUS || mail.warn
      ? icon("suspicious")
      : mail.group === GROUP.PROTECTED
        ? icon("protected")
        : null;
  const props = {
    label,
    long: true,
    rows: app.mails.items,
    onrow: (mail) => page.open(mail),
    onmenu: page.mailMenu,
    cls: (mail, i) =>
      `mail${mail.seen ? "" : " new"}${selected.has(mail.id) ? " sel" : ""}${i === app.cursor ? " at" : ""}`,
    cols: [
      {
        at: "lead",
        w: "18px",
        text: all,
        cell: (mail) =>
          tick(selected.has(mail.id), tr("select"), (event) => {
            if (event.target.checked) selected.add(mail.id);
            else selected.delete(mail.id);
            renderList();
          }),
      },
      { at: "lead", w: "34px", cell: (mail) => avatar(mail.name, mail.addr) },
      {
        at: "main",
        w: "minmax(90px, 180px)",
        key: "from",
        text: tr("col-from"),
        up: true,
        cell: (mail) => el("span", { class: "from cut" }, glow(mail.name || shown(mail)) || tr("no-sender")),
      },
      {
        at: "sub",
        key: "subject",
        text: tr("col-subject"),
        up: true,
        cell: (mail) =>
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
          ),
      },
      {
        w: "auto",
        cell: (mail) =>
          el(
            "span",
            { class: "end" },
            mail.hit && chip(tr("hit-" + mail.hit), "grey"),
            mail.flagged && icon("star", "starred"),
            mark(mail),
            mail.folder && mail.group !== GROUP.SPAM && chip(mail.folder.split(/[/.]/).pop(), "grey"),
            !app.account &&
              (mail.group !== GROUP.OTHER || folder()?.role) &&
              app.state.accounts.length > 1 &&
              chip(accName(mail.account), "grey"),
          ),
      },
      {
        at: "side",
        w: single ? "60px" : "112px",
        right: true,
        key: "date",
        text: tr("col-date"),
        cell: (mail) => [
          el("span", { class: "when num" }, when(mail.date)),
          !single &&
            el(
              "span",
              { class: "acts over" },
              !spam && [
                starBtn([mail], true),
                mail.group !== GROUP.SUSPICIOUS &&
                  mail.group !== GROUP.OTHER &&
                  iconBtn("archive", tr("archive"), () => archive([mail.id])),
                mail.group !== GROUP.OTHER && iconBtn("remove", tr("delete"), () => trash([mail.id])),
              ],
            ),
        ],
      },
      single && {
        at: "acts",
        w: Math.max(TOOL, ...app.mails.items.slice(0, MEASURED).map((mail) => widthOf(tools(mail)))) + "px",
        cell: (mail) => el("div", { class: "acts" }, tools(mail)),
      },
    ].filter(Boolean),
  };
  const order = sortOf("mail");
  if (parse().kind === "key" && order.key === "date" && !order.asc && !app.query) {
    props.above = cameNow;
    props.done = (mail) => mail.seen;
  }
  return live ? table(props) : dataTable("mail", props);
}

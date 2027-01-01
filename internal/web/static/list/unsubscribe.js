import { count1, when } from "../base/format.js";
import { num, tr } from "../base/l10n.js";
import { avatar, chip, el, iconBtn, twoLines, wordsOf } from "../base/ui.js";
import { archive, trash } from "../core/decide.js";
import { bar, scroll } from "../core/frames.js";
import { accName } from "../core/groups.js";
import { shown } from "../core/route.js";
import { dataTable } from "../core/sorting.js";
import { app, page, sum } from "../core/state.js";
import { left, unsubBtn } from "../core/unsub.js";
import { nothing } from "./blank.js";

export function unsubList() {
  const ls = app.leaves.filter(
    (l) =>
      (sum(l.inbox) || sum(l.spam)) &&
      wordsOf(app.query).every((w) =>
        wordsOf(l.name + " " + l.sender)
          .join(" ")
          .includes(w),
      ),
  );
  const mine = (l) => (app.account ? (l.ids[app.account] ?? []) : Object.values(l.ids).flat());
  const box = (l) => mine(l).filter((id) => id > 0); // spam has negative numbers
  const mailOf = (l) => (app.account && l.mails[app.account]) || l.mail;
  const total = (l) => sum(l.inbox) + sum(l.spam);
  const ids = (l) => [...new Set([...Object.keys(l.inbox), ...Object.keys(l.spam)])].map(Number);
  return [
    bar(tr("unsubscribe"), el("span", { class: "dim num" }, num(ls.length))),
    scroll(
      ls.length
        ? dataTable("unsub", {
            label: tr("senders"),
            rows: ls,
            cls: () => "group",
            onrow: (l) => page.open(mailOf(l)),
            cols: [
              { at: "lead", w: "34px", cell: (l) => avatar(l.name, l.sender) },
              {
                at: "main",
                key: "sender",
                text: tr("col-sender"),
                up: true,
                by: (l) => l.name || l.sender,
                cell: (l) => twoLines(l.name || shown(l), l.name && shown(l)),
              },
              {
                at: "sub",
                w: "minmax(0, 1.6fr)",
                key: "last",
                text: tr("col-last"),
                up: true,
                by: (l) => mailOf(l).subject,
                cell: (l) =>
                  el(
                    "span",
                    { class: "end" },
                    l.unsub.risky && chip(tr("risky"), "red"),
                    sum(l.spam) > 0 && chip(tr("group-spam"), "grey"),
                    l.still && chip(tr("still-writes"), "amber"),
                    el("span", { class: "cut" }, mailOf(l).subject || tr("no-subject")),
                  ),
              },
              {
                w: "auto",
                cell: (l) =>
                  el(
                    "span",
                    { class: "end" },
                    !app.account && app.state.accounts.length > 1 && ids(l).map((id) => chip(accName(id), "grey")),
                  ),
              },
              {
                w: "64px",
                right: true,
                key: "latest",
                text: tr("col-latest"),
                by: (l) => mailOf(l).date,
                cell: (l) => el("span", { class: "when num" }, when(mailOf(l).date)),
              },
              {
                at: "side",
                w: "64px",
                right: true,
                key: "count",
                text: tr("col-mails"),
                by: total,
                cell: (l) => count1(total(l)),
              },
              {
                at: "acts",
                w: "144px",
                cell: (l) =>
                  el(
                    "div",
                    { class: "acts" },
                    l.unsub.method === "link" && iconBtn("ok", tr("unsub-left"), () => left(l.id)),
                    unsubBtn(l.id, l.unsub, l.name || l.sender, mailOf(l)),
                    box(l).length > 0
                      ? iconBtn("archive", tr("leave-archive"), () => archive(box(l)))
                      : el("span", { class: "ib" }),
                    mine(l).length > 0
                      ? iconBtn("remove", tr("leave-delete"), () => trash(mine(l)))
                      : el("span", { class: "ib" }),
                  ),
              },
            ],
          })
        : nothing(),
    ),
  ];
}

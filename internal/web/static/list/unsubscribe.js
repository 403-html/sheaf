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
  const senders = app.leaves.filter(
    (sender) =>
      (sum(sender.inbox) || sum(sender.spam)) &&
      wordsOf(app.query).every((word) =>
        wordsOf(sender.name + " " + sender.sender)
          .join(" ")
          .includes(word),
      ),
  );
  const mine = (sender) => (app.account ? (sender.ids[app.account] ?? []) : Object.values(sender.ids).flat());
  const box = (sender) => mine(sender).filter((id) => id > 0); // spam has negative numbers
  const mailOf = (sender) => (app.account && sender.mails[app.account]) || sender.mail;
  const total = (sender) => sum(sender.inbox) + sum(sender.spam);
  const ids = (sender) => [...new Set([...Object.keys(sender.inbox), ...Object.keys(sender.spam)])].map(Number);
  return [
    bar(tr("unsubscribe"), el("span", { class: "dim num" }, num(senders.length))),
    scroll(
      senders.length
        ? dataTable("unsub", {
            label: tr("senders"),
            rows: senders,
            cls: () => "group",
            onrow: (sender) => page.open(mailOf(sender)),
            cols: [
              { at: "lead", w: "34px", cell: (sender) => avatar(sender.name, sender.sender) },
              {
                at: "main",
                key: "sender",
                text: tr("col-sender"),
                up: true,
                by: (sender) => sender.name || sender.sender,
                cell: (sender) => twoLines(sender.name || shown(sender), sender.name && shown(sender)),
              },
              {
                at: "sub",
                w: "minmax(0, 1.6fr)",
                key: "last",
                text: tr("col-last"),
                up: true,
                by: (sender) => mailOf(sender).subject,
                cell: (sender) =>
                  el(
                    "span",
                    { class: "end" },
                    sender.unsub.risky && chip(tr("risky"), "red"),
                    sum(sender.spam) > 0 && chip(tr("group-spam"), "grey"),
                    sender.still && chip(tr("still-writes"), "amber"),
                    el("span", { class: "cut" }, mailOf(sender).subject || tr("no-subject")),
                  ),
              },
              {
                w: "auto",
                cell: (sender) =>
                  el(
                    "span",
                    { class: "end" },
                    !app.account && app.state.accounts.length > 1 && ids(sender).map((id) => chip(accName(id), "grey")),
                  ),
              },
              {
                w: "64px",
                right: true,
                key: "latest",
                text: tr("col-latest"),
                by: (sender) => mailOf(sender).date,
                cell: (sender) => el("span", { class: "when num" }, when(mailOf(sender).date)),
              },
              {
                at: "side",
                w: "64px",
                right: true,
                key: "count",
                text: tr("col-mails"),
                by: total,
                cell: (sender) => count1(total(sender)),
              },
              {
                at: "acts",
                w: "144px",
                cell: (sender) =>
                  el(
                    "div",
                    { class: "acts" },
                    sender.unsub.method === "link" && iconBtn("ok", tr("unsub-left"), () => left(sender.id)),
                    unsubBtn(sender.id, sender.unsub, sender.name || sender.sender, mailOf(sender)),
                    box(sender).length > 0
                      ? iconBtn("archive", tr("leave-archive"), () => archive(box(sender)))
                      : el("span", { class: "ib" }),
                    mine(sender).length > 0
                      ? iconBtn("remove", tr("leave-delete"), () => trash(mine(sender)))
                      : el("span", { class: "ib" }),
                  ),
              },
            ],
          })
        : nothing(),
    ),
  ];
}

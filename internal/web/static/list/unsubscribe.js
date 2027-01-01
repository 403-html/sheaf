import { count1, when } from "../base/format.js";
import { num, tr } from "../base/l10n.js";
import { avatar, chip, el, iconBtn, twoLines, wordsOf } from "../base/ui.js";
import { archive, trash } from "../core/decide.js";
import { bar, scroll } from "../core/frames.js";
import { accName } from "../core/groups.js";
import { waiting } from "../core/queue.js";
import { shown } from "../core/route.js";
import { dataTable } from "../core/sorting.js";
import { app, page, sum } from "../core/state.js";
import { left, unsubBtn } from "../core/unsub.js";
import { nothing } from "./blank.js";

const isLeaving = (id) => waiting().some((step) => step.ids?.has(id));
const idsOf = (sender) => (app.account ? (sender.ids[app.account] ?? []) : Object.values(sender.ids).flat());
const mine = (sender) => idsOf(sender).filter((id) => !isLeaving(id));
const mailOf = (sender) => (app.account && sender.mails[app.account]) || sender.mail;
const total = (sender) => sum(sender.inbox) + sum(sender.spam) - idsOf(sender).filter(isLeaving).length;
const isFound = (sender) => {
  const words = wordsOf(sender.name + " " + sender.sender).join(" ");
  return wordsOf(app.query).every((word) => words.includes(word));
};
export function unsubList() {
  const senders = app.leaves.filter((sender) => total(sender) && isFound(sender));
  return [
    bar(tr("unsubscribe"), el("span", { class: "dim num" }, num(senders.length))),
    scroll(senders.length ? unsubTable(senders) : nothing()),
  ];
}
const unsubTable = (senders) =>
  dataTable("unsub", {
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
        cell: lastCell,
      },
      { w: "auto", cell: accountCell },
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
      { at: "acts", w: "144px", cell: actCell },
    ],
  });
const lastCell = (sender) =>
  el(
    "span",
    { class: "end" },
    sender.unsub.risky && chip(tr("risky"), "red"),
    sum(sender.spam) > 0 && chip(tr("group-spam"), "grey"),
    sender.still && chip(tr("still-writes"), "amber"),
    el("span", { class: "cut" }, mailOf(sender).subject || tr("no-subject")),
  );
function accountCell(sender) {
  const ids = [...new Set([...Object.keys(sender.inbox), ...Object.keys(sender.spam)])].map(Number);
  const isMany = !app.account && app.state.accounts.length > 1;
  return el("span", { class: "end" }, isMany && ids.map((id) => chip(accName(id), "grey")));
}
function actCell(sender) {
  const inInbox = mine(sender).filter((id) => id > 0); // spam has negative numbers
  const gap = () => el("span", { class: "ib" });
  return el(
    "div",
    { class: "acts" },
    sender.unsub.method === "link" && iconBtn("ok", tr("unsub-left"), () => left(sender.id)),
    unsubBtn(sender.id, sender.unsub, sender.name || sender.sender, mailOf(sender)),
    inInbox.length > 0 ? iconBtn("archive", tr("leave-archive"), () => archive(inInbox)) : gap(),
    mine(sender).length > 0 ? iconBtn("remove", tr("leave-delete"), () => trash(mine(sender))) : gap(),
  );
}

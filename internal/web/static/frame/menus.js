import { GROUPS, bare } from "../base/format.js";
import { tr } from "../base/l10n.js";
import { actions, el, iconBtn, toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { archive, banBtn, rowTools, sortBtns, toInbox, toSpam, trash } from "../core/decide.js";
import { canSpam, inGroup, rowOf } from "../core/groups.js";
import { unsafeMail } from "../core/links.js";
import { flag, starBtn } from "../core/marks.js";
import { readAll } from "../core/read.js";
import { folder, isMine, parse, searchBox, roleIn } from "../core/route.js";
import { app, chosen, count, page, selected } from "../core/state.js";
import { unsubBtn } from "../core/unsub.js";

// The buttons of a row, with their names. A line comes before each part.
const itemsOf = (...parts) =>
  parts
    .map((part) =>
      part
        .flat(Infinity)
        .filter(Boolean)
        .map((button) => button.item ?? button),
    )
    .filter((part) => part.length)
    .flatMap((part, i) => (i ? [{ ...part[0], line: true }, ...part.slice(1)] : part));
// "from" is the account that writes. Without it there is no "write": for suspicious mail.
const bySender = (addr, from) =>
  addr.includes("@")
    ? [
        from && { icon: "send", text: tr("write-to"), run: () => page.write({ account: from, to: addr }) },
        {
          icon: "search",
          text: tr("ctx-from"),
          run: () => {
            searchBox.value = addr;
            page.search("groups");
          },
        },
        {
          icon: "copy",
          text: tr("ctx-copy"),
          run: () =>
            navigator.clipboard.writeText(addr).then(
              () => toast(tr("ctx-copied")),
              () => toast(addr),
            ),
        },
      ].filter(Boolean)
    : [];
// An address that opens a menu.
export const address = (addr, mail, inner = addr, cls = "") =>
  el(
    "button",
    {
      type: "button",
      class: "addr " + cls,
      title: tr("address-menu", { addr: bare(addr) }),
      "aria-haspopup": "menu",
      onclick: (event) => actions(event.currentTarget, bySender(bare(addr), !unsafeMail(mail) && mail.account)),
    },
    inner,
  );
export function rowMenu(row) {
  if (chosen.size > 1 && chosen.has(row.key))
    return itemsOf(...page.bulk(app.state.rows.filter((one) => chosen.has(one.key))));
  const id = Object.keys(row.counts)
    .map(Number)
    .find((accountId) => !app.account || accountId === app.account);
  const tools = rowTools(row, true);
  const bin = tools.filter((button) => button.item.icon === "remove");
  const extra = [GROUP.SUSPICIOUS, GROUP.PATTERNS].includes(row.group) && banBtn(row.sender, row);
  return itemsOf(
    [
      {
        icon: "read",
        text: tr("ctx-open"),
        run: () => {
          location.hash = encodeURIComponent("key/" + row.key);
        },
      },
    ],
    [...tools.filter((button) => !bin.includes(button)), extra],
    bySender(row.sender, row.group !== GROUP.SUSPICIOUS && row.group !== GROUP.SPAM && id),
    bin,
  );
}
// A right click on a selected mail works for all selected mails.
export function mailMenu(mail) {
  const mails = selected.has(mail.id) ? app.mails.items.filter((listed) => selected.has(listed.id)) : [mail];
  const ids = mails.map((each) => each.id);
  const one = mails.length === 1;
  const group = mail.group;
  const row = rowOf(mail.key);
  const plain = group < GROUP.SPAM;
  const box = folder();
  const role = roleIn(box);
  const seen = mails.some((each) => !each.seen);
  const risky = mails.some((each) => each.group === GROUP.SUSPICIOUS);
  return itemsOf(
    (one && [
      { icon: "read", text: tr("ctx-open"), run: () => page.open(mail) },
      !unsafeMail(mail) &&
        group !== GROUP.OTHER && {
          icon: "reply",
          text: tr("reply"),
          run: async () => {
            await page.open(mail);
            if (app.current === mail) page.reply(false);
          },
        },
      isMine(mail) &&
        role !== "drafts" && {
          icon: "copy",
          text: tr("send-similar"),
          run: async () => {
            await page.open(mail);
            if (app.current === mail) page.similar();
          },
        },
    ]) ||
      [],
    group !== GROUP.SPAM
      ? [
          starBtn(mails),
          iconBtn(seen ? "read" : "unread", tr(seen ? "mark-read" : "mark-unread"), () => flag(ids, true, seen)),
        ]
      : [],
    one && plain
      ? [
          row &&
            group !== GROUP.SINGLE &&
            parse().kind !== "key" &&
            iconBtn(GROUPS[group], tr("show-group"), () => {
              location.hash = encodeURIComponent("key/" + mail.key);
            }),
          sortBtns({ sender: mail.addr, subject: mail.subject, group, why: row?.reasons, pat: row?.pattern }),
        ]
      : [],
    [
      group === GROUP.SPAM || (group === GROUP.OTHER && !["sent", "drafts"].includes(role))
        ? iconBtn("toinbox", tr(group === GROUP.SPAM ? "not-spam" : "move-to-inbox"), () => toInbox(ids))
        : null,
      plain && !risky && iconBtn("archive", tr("archive"), () => archive(ids)),
      plain && canSpam(mails) && iconBtn("spam", tr("group-spam"), () => toSpam(ids)),
      one && plain && group !== GROUP.PROTECTED && banBtn(mail.addr),
    ],
    one
      ? [
          mail.unsub && !unsafeMail(mail) && unsubBtn(mail.id, mail.unsub, mail.name || mail.addr),
          bySender(mail.addr, !unsafeMail(mail) && mail.account),
        ]
      : [],
    group !== GROUP.OTHER ? [iconBtn("remove", tr("delete"), () => trash(ids))] : [],
  );
}
// A page of the left menu can only mark its mail as read.
export const viewMenu = (to) => {
  const [kind, arg, sub] = to.split("/");
  const group = Number(arg);
  if (kind === "f") return [];
  if (sub) return page.groupItems(sub);
  if (group === GROUP.PROTECTED && kind === "g")
    return [
      ...(count(app.state.rows.filter(inGroup(GROUP.PROTECTED)), "unread")
        ? [{ icon: "read", text: tr("read-all"), run: () => readAll({ Group: GROUP.PROTECTED }) }]
        : []),
      { icon: "plus", text: tr("group-new"), run: () => page.editGroup() },
    ];
  let rows = [];
  if (to === "inbox") rows = app.state.rows.filter((row) => row.group !== GROUP.SPAM);
  else if (kind === "g" && group < GROUP.SPAM) rows = app.state.rows.filter(inGroup(group));
  return count(rows, "unread")
    ? [{ icon: "read", text: tr("read-all"), run: () => readAll(kind === "g" ? { Group: group } : {}) }]
    : [];
};

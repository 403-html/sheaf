import { GROUPS, bare } from "../base/format.js";
import { tr } from "../base/l10n.js";
import { actions, el, iconBtn, toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { archive, banBtn, rowTools, sortBtns, toInbox, toSpam, trash } from "../core/decide.js";
import { canSpam, inGroup, rowOf } from "../core/groups.js";
import { unsafeMail } from "../core/links.js";
import { flag, starBtn } from "../core/marks.js";
import { readAll } from "../core/read.js";
import { folder, isMine, parse, q, roleIn } from "../core/route.js";
import { app, chosen, count, page, selected } from "../core/state.js";
import { unsubBtn } from "../core/unsub.js";

// The buttons of a row, with their names. A line comes before each part.
const itemsOf = (...parts) =>
  parts
    .map((p) =>
      p
        .flat(3)
        .filter(Boolean)
        .map((b) => b.item ?? b),
    )
    .filter((p) => p.length)
    .flatMap((p, i) => (i ? [{ ...p[0], line: true }, ...p.slice(1)] : p));
// "from" is the account that writes. Without it there is no "write": for suspicious mail.
const bySender = (addr, from) =>
  addr.includes("@")
    ? [
        from && { icon: "send", text: tr("write-to"), run: () => page.write({ account: from, to: addr }) },
        {
          icon: "search",
          text: tr("ctx-from"),
          run: () => {
            q.value = addr;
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
export const address = (addr, m, inner = addr, cls = "") =>
  el(
    "button",
    {
      type: "button",
      class: "addr " + cls,
      title: tr("address-menu", { addr: bare(addr) }),
      "aria-haspopup": "menu",
      onclick: (e) => actions(e.currentTarget, bySender(bare(addr), !unsafeMail(m) && m.account)),
    },
    inner,
  );
export function rowMenu(r) {
  if (chosen.size > 1 && chosen.has(r.key))
    return itemsOf(...page.bulk(app.state.rows.filter((x) => chosen.has(x.key))));
  const id = Object.keys(r.counts)
    .map(Number)
    .find((x) => !app.account || x === app.account);
  const tools = rowTools(r, true);
  const bin = tools.filter((b) => b.item.icon === "remove");
  const extra = [GROUP.SUSPICIOUS, GROUP.PATTERNS].includes(r.group) && banBtn(r.sender, r);
  return itemsOf(
    [
      {
        icon: "read",
        text: tr("ctx-open"),
        run: () => {
          location.hash = encodeURIComponent("key/" + r.key);
        },
      },
    ],
    [...tools.filter((b) => !bin.includes(b)), extra],
    bySender(r.sender, r.group !== GROUP.SUSPICIOUS && r.group !== GROUP.SPAM && id),
    bin,
  );
}
// A right click on a selected mail works for all selected mails.
export function mailMenu(m) {
  const ms = selected.has(m.id) ? app.mails.items.filter((x) => selected.has(x.id)) : [m];
  const ids = ms.map((x) => x.id);
  const one = ms.length === 1;
  const g = m.group;
  const row = rowOf(m.key);
  const plain = g < GROUP.SPAM;
  const box = folder();
  const role = roleIn(box);
  const seen = ms.some((x) => !x.seen);
  const risky = ms.some((x) => x.group === GROUP.SUSPICIOUS);
  return itemsOf(
    (one && [
      { icon: "read", text: tr("ctx-open"), run: () => page.open(m) },
      !unsafeMail(m) &&
        g !== GROUP.OTHER && {
          icon: "reply",
          text: tr("reply"),
          run: async () => {
            await page.open(m);
            if (app.current === m) page.reply(false);
          },
        },
      isMine(m) &&
        role !== "drafts" && {
          icon: "copy",
          text: tr("send-similar"),
          run: async () => {
            await page.open(m);
            if (app.current === m) page.similar();
          },
        },
    ]) ||
      [],
    g !== GROUP.SPAM
      ? [
          starBtn(ms),
          iconBtn(seen ? "read" : "unread", tr(seen ? "mark-read" : "mark-unread"), () => flag(ids, true, seen)),
        ]
      : [],
    one && plain
      ? [
          row &&
            g !== GROUP.SINGLE &&
            parse().kind !== "key" &&
            iconBtn(GROUPS[g], tr("show-group"), () => {
              location.hash = encodeURIComponent("key/" + m.key);
            }),
          sortBtns(m.addr, m.subject, g, row?.reasons, row?.pattern),
        ]
      : [],
    [
      g === GROUP.SPAM || (g === GROUP.OTHER && !["sent", "drafts"].includes(role))
        ? iconBtn("toinbox", tr(g === GROUP.SPAM ? "not-spam" : "move-to-inbox"), () => toInbox(ids))
        : null,
      plain && !risky && iconBtn("archive", tr("archive"), () => archive(ids)),
      plain && canSpam(ms) && iconBtn("spam", tr("group-spam"), () => toSpam(ids)),
      one && plain && g !== GROUP.PROTECTED && banBtn(m.addr),
    ],
    one
      ? [
          m.unsub && !unsafeMail(m) && unsubBtn(m.id, m.unsub, m.name || m.addr),
          bySender(m.addr, !unsafeMail(m) && m.account),
        ]
      : [],
    g !== GROUP.OTHER ? [iconBtn("remove", tr("delete"), () => trash(ids))] : [],
  );
}
// A page of the left menu can only mark its mail as read.
export const viewMenu = (to) => {
  const [kind, arg, sub] = to.split("/");
  const g = Number(arg);
  if (kind === "f") return [];
  if (sub) return page.groupItems(sub);
  if (g === GROUP.PROTECTED && kind === "g")
    return [
      ...(count(app.state.rows.filter(inGroup(2)), "unread")
        ? [{ icon: "read", text: tr("read-all"), run: () => readAll({ Group: 2 }) }]
        : []),
      { icon: "plus", text: tr("group-new"), run: () => page.editGroup() },
    ];
  const rows =
    kind === "g" && g < GROUP.SPAM
      ? app.state.rows.filter(inGroup(g))
      : to === "inbox"
        ? app.state.rows.filter((r) => r.group !== GROUP.SPAM)
        : [];
  return count(rows, "unread")
    ? [{ icon: "read", text: tr("read-all"), run: () => readAll(kind === "g" ? { Group: g } : {}) }]
    : [];
};

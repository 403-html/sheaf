import { GROUPS, ago, bare, size } from "../base/format.js";
import { locale, num, srv, tr } from "../base/l10n.js";
import { avatar, chip, el, icon, iconBtn, toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "../core/api.js";
import { accName, nameOf, placeName } from "../core/groups.js";
import { unsafeMail } from "../core/links.js";
import { pref } from "../core/look.js";
import { isMine, q, shown } from "../core/route.js";
import { $, app, count, page, sum } from "../core/state.js";

export function printMail() {
  const m = app.current;
  if (m?.body && !unsafeMail(m) && app.state.window)
    return api(`window/print/${m.id}?lang=${locale()}${app.images ? "&images" : ""}`, {}).catch((e) =>
      toast(srv(e.message), { bad: true }),
    );
  if (m?.body && !unsafeMail(m))
    window.open(`api/mail/${m.id}/print?lang=${locale()}${app.images ? "&images" : ""}`, "_blank", "noopener");
}
// The sent folder lists the people that got the mail, so its name is not the writer.
const writer = (m) => (m.group === GROUP.OTHER && isMine(m) ? tr("me") : m.name);
export function senderView(m, b) {
  const all = b ? [...b.to, ...b.cc] : [];
  const [before, after] = tr("to-names", { names: "|" }).split("|");
  const open = app.state.prefs.details === "1";
  const d = new Date(m.date * 1000);
  const more =
    b &&
    el(
      "button",
      {
        type: "button",
        class: "unfold",
        "aria-expanded": String(open),
        "aria-controls": "facts",
        title: tr("details"),
        onclick: () => {
          const on = $("#facts").hidden;
          $("#facts").hidden = !on;
          more.setAttribute("aria-expanded", String(on));
          pref("details", on ? "1" : ""); // no new render: the mail text keeps its place
        },
      },
      all.length > 3 ? `+${all.length - 3}` : all.length ? "" : tr("details"),
      icon("down"),
    );
  const line =
    more &&
    el(
      "div",
      { class: "tos" },
      all.length > 0 &&
        el(
          "span",
          { class: "cut" },
          before,
          all.slice(0, 3).map((x, i) => [i > 0 && ", ", page.address(x, m, nameOf(x))]),
          after,
        ),
      more,
    );
  const name = writer(m);
  return el(
    "div",
    { class: "sender" },
    avatar(name, m.addr),
    el(
      "div",
      {},
      page.address(
        m.addr,
        m,
        [el("b", { class: "cut" }, name || shown(m)), name && el("span", { class: "cut dim" }, shown(m))],
        "whom",
      ),
      line || el("div", { class: "dim" }, "\u00a0"),
    ),
    el(
      "div",
      { class: "date" },
      el(
        "div",
        {},
        d.toLocaleString(locale(), {
          weekday: "short",
          day: "numeric",
          month: "short",
          ...(d.getFullYear() !== new Date().getFullYear() && { year: "numeric" }),
          hour: "2-digit",
          minute: "2-digit",
        }),
      ),
      el("div", { class: "dim" }, ago(m.date)),
    ),
  );
}
const placeOf = (m, box) => m.folder || box?.name || tr("place-inbox");
export function factsView(m, row, box) {
  const n = row ? sum(row.counts) : 0;
  const files = m.body?.files.length;
  const all = [
    row &&
      GROUPS[m.group] &&
      el(
        "button",
        {
          type: "button",
          class: "chip c-grey",
          title: tr("show-group"),
          onclick: () => {
            location.hash = encodeURIComponent("key/" + m.key);
          },
        },
        icon(row.mine ? "send" : GROUPS[m.group]),
        placeName(row),
        n > 1 && el("span", { class: "num" }, num(n)),
      ),
    (m.folder || box) && m.group !== GROUP.SPAM && chip(placeOf(m, box), "grey"),
    app.state.accounts.length > 1 && chip(accName(m.account), "grey"),
    files > 0 && chip(tr("n-files", { n: files }), "grey"),
  ].filter(Boolean);
  return all.length > 0 && el("div", { class: "facts" }, all);
}
// Everything that the mail says about itself. A server wrote the checks, so its name is there.
export function detailsView(m, b, row, box) {
  const o = b.origin;
  const lines = (l) => l.length > 0 && l.map((x) => el("div", {}, page.address(x, m)));
  const from = app.state.rows.filter((r) => r.sender === m.addr);
  const n = count(from, "counts");
  const fresh = count(from, "unread");
  const copy = (text, tip) =>
    iconBtn("copy", tr(tip), () =>
      navigator.clipboard.writeText(text).then(
        () => toast(tr("copied")),
        () => toast(text),
      ),
    );
  const list = [
    ["col-from", [page.address(m.addr, m, writer(m) ? `${writer(m)} <${m.addr}>` : m.addr), copy(m.addr, "ctx-copy")]],
    ["real-sender", m.real && [m.real, copy(m.real, "ctx-copy")]],
    ["to", lines(b.to)],
    ["cc", lines(b.cc)],
    ["bcc", lines(b.bcc)],
    ["reply-to", b.replyTo.some((x) => bare(x) !== m.addr.toLowerCase()) && lines(b.replyTo)],
    ["col-date", new Date(m.date * 1000).toLocaleString(locale(), { dateStyle: "full", timeStyle: "medium" })],
    ["place", `${accName(m.account)}, ${placeOf(m, box)}`],
    [
      "this-sender",
      n > 0 &&
        el(
          "button",
          {
            type: "button",
            class: "link",
            onclick: () => {
              q.value = m.addr;
              page.search("groups");
            },
          },
          tr("sender-mails", { n, fresh }),
        ),
    ],
    ["mail-size", b.size > 0 && size(b.size)],
    ["mail-list", o.list],
    ["sent-by", o.sentBy],
    ["signed-by", o.signedBy.join(", ")],
    [
      "checks",
      o.checks.length > 0 && [
        o.checks.map((c) => chip(`${c.name} ${c.result}`, /fail/.test(c.result) ? "red" : "grey")),
        el("span", { class: "dim" }, o.checkedBy),
      ],
    ],
    [
      "mail-id",
      o.messageId && [el("span", { class: "cut", title: o.messageId }, o.messageId), copy(o.messageId, "copy-id")],
    ],
  ];
  return el(
    "dl",
    { id: "facts", hidden: app.state.prefs.details !== "1", tabindex: 0, "aria-label": tr("details") },
    list
      .filter(([, v]) => v)
      .map(([k, v]) => [
        el("dt", {}, tr(k)),
        el("dd", { class: k === "to" || k === "cc" || k === "bcc" || k === "reply-to" ? "list" : "" }, v),
      ]),
  );
}
export const links = (t, m) =>
  t
    .split(/(https?:\/\/[^\s<>"]+[^\s<>".,;:!?)\]]|\b[\w.+-]{1,64}@[\w-]+(?:\.[\w-]+)+)/)
    .map((x, i) =>
      i % 2
        ? !/^https?:/.test(x)
          ? page.address(x, m)
          : el("a", { href: x, target: "_blank", rel: "noopener noreferrer" }, x)
        : x,
    );

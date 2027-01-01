import { GROUPS, ago, bare, size } from "../base/format.js";
import { locale, num, srv, tr } from "../base/l10n.js";
import { avatar, chip, el, icon, iconBtn, toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "../core/api.js";
import { accName, nameOf, placeName } from "../core/groups.js";
import { unsafeMail } from "../core/links.js";
import { pref } from "../core/look.js";
import { isMine, searchBox, shown } from "../core/route.js";
import { $, app, count, page, sum } from "../core/state.js";

const SHOWN = 3; // names in the short line
export function printMail() {
  const mail = app.current;
  if (mail?.body && !unsafeMail(mail) && app.state.window)
    return api(`window/print/${mail.id}?lang=${locale()}${app.images ? "&images" : ""}`, {}).catch((error) =>
      toast(srv(error.message), { bad: true }),
    );
  if (mail?.body && !unsafeMail(mail))
    window.open(`api/mail/${mail.id}/print?lang=${locale()}${app.images ? "&images" : ""}`, "_blank", "noopener");
}
// The sent folder lists the people that got the mail, so its name is not the writer.
const writer = (mail) => (mail.group === GROUP.OTHER && isMine(mail) ? tr("me") : mail.name);
export function senderView(mail, body) {
  const all = body ? [...body.to, ...body.cc] : [];
  const [before, after] = tr("to-names", { names: "|" }).split("|");
  const open = app.state.prefs.details === "1";
  const date = new Date(mail.date * 1000);
  const more =
    body &&
    el(
      "button",
      {
        type: "button",
        class: "unfold",
        "aria-expanded": String(open),
        "aria-controls": "facts",
        title: tr("details"),
        onclick: () => {
          const opens = $("#facts").hidden;
          $("#facts").hidden = !opens;
          more.setAttribute("aria-expanded", String(opens));
          pref("details", opens ? "1" : ""); // no new render: the mail text keeps its place
        },
      },
      !all.length && tr("details"),
      all.length > SHOWN && `+${all.length - SHOWN}`,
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
          all.slice(0, SHOWN).map((person, i) => [i > 0 && ", ", page.address(person, mail, nameOf(person))]),
          after,
        ),
      more,
    );
  const name = writer(mail);
  return el(
    "div",
    { class: "sender" },
    avatar(name, mail.addr),
    el(
      "div",
      {},
      page.address(
        mail.addr,
        mail,
        [el("b", { class: "cut" }, name || shown(mail)), name && el("span", { class: "cut dim" }, shown(mail))],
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
        date.toLocaleString(locale(), {
          weekday: "short",
          day: "numeric",
          month: "short",
          ...(date.getFullYear() !== new Date().getFullYear() && { year: "numeric" }),
          hour: "2-digit",
          minute: "2-digit",
        }),
      ),
      el("div", { class: "dim" }, ago(mail.date)),
    ),
  );
}
const placeOf = (mail, box) => mail.folder || box?.name || tr("place-inbox");
export function factsView(mail, row, box) {
  const total = row ? sum(row.counts) : 0;
  const files = mail.body?.files.length;
  const all = [
    row &&
      GROUPS[mail.group] &&
      el(
        "button",
        {
          type: "button",
          class: "chip c-grey",
          title: tr("show-group"),
          onclick: () => {
            location.hash = encodeURIComponent("key/" + mail.key);
          },
        },
        icon(row.mine ? "send" : GROUPS[mail.group]),
        placeName(row),
        total > 1 && el("span", { class: "num" }, num(total)),
      ),
    (mail.folder || box) && mail.group !== GROUP.SPAM && chip(placeOf(mail, box), "grey"),
    app.state.accounts.length > 1 && chip(accName(mail.account), "grey"),
    files > 0 && chip(tr("n-files", { n: files }), "grey"),
  ].filter(Boolean);
  return all.length > 0 && el("div", { class: "facts" }, all);
}
// Everything that the mail says about itself. A server wrote the checks, so its name is there.
export function detailsView(mail, body, row, box) {
  const origin = body.origin;
  const lines = (people) => people.length > 0 && people.map((person) => el("div", {}, page.address(person, mail)));
  const from = app.state.rows.filter((other) => other.sender === mail.addr);
  const total = count(from, "counts");
  const fresh = count(from, "unread");
  const copy = (text, tip) =>
    iconBtn("copy", tr(tip), () =>
      navigator.clipboard.writeText(text).then(
        () => toast(tr("copied")),
        () => toast(text),
      ),
    );
  const list = [
    [
      "col-from",
      [
        page.address(mail.addr, mail, writer(mail) ? `${writer(mail)} <${mail.addr}>` : mail.addr),
        copy(mail.addr, "ctx-copy"),
      ],
    ],
    ["real-sender", mail.real && [mail.real, copy(mail.real, "ctx-copy")]],
    ["to", lines(body.to)],
    ["cc", lines(body.cc)],
    ["bcc", lines(body.bcc)],
    ["reply-to", body.replyTo.some((address) => bare(address) !== mail.addr.toLowerCase()) && lines(body.replyTo)],
    ["col-date", new Date(mail.date * 1000).toLocaleString(locale(), { dateStyle: "full", timeStyle: "medium" })],
    ["place", `${accName(mail.account)}, ${placeOf(mail, box)}`],
    [
      "this-sender",
      total > 0 &&
        el(
          "button",
          {
            type: "button",
            class: "link",
            onclick: () => {
              searchBox.value = mail.addr;
              page.search("groups");
            },
          },
          tr("sender-mails", { n: total, fresh }),
        ),
    ],
    ["mail-size", body.size > 0 && size(body.size)],
    ["mail-list", origin.list],
    ["sent-by", origin.sentBy],
    ["signed-by", origin.signedBy.join(", ")],
    [
      "checks",
      origin.checks.length > 0 && [
        origin.checks.map((check) => chip(`${check.name} ${check.result}`, /fail/.test(check.result) ? "red" : "grey")),
        el("span", { class: "dim" }, origin.checkedBy),
      ],
    ],
    [
      "mail-id",
      origin.messageId && [
        el("span", { class: "cut", title: origin.messageId }, origin.messageId),
        copy(origin.messageId, "copy-id"),
      ],
    ],
  ];
  return el(
    "dl",
    { id: "facts", hidden: app.state.prefs.details !== "1", tabindex: 0, "aria-label": tr("details") },
    list
      .filter(([, value]) => value)
      .map(([key, value]) => [
        el("dt", {}, tr(key)),
        el("dd", { class: key === "to" || key === "cc" || key === "bcc" || key === "reply-to" ? "list" : "" }, value),
      ]),
  );
}
export const links = (text, mail) =>
  text.split(/(https?:\/\/[^\s<>"]+[^\s<>".,;:!?)\]]|\b[\w.+-]{1,64}@[\w-]+(?:\.[\w-]+)+)/).map((piece, i) => {
    if (i % 2 === 0) return piece; // the text between two matches
    return /^https?:/.test(piece)
      ? el("a", { href: piece, target: "_blank", rel: "noopener noreferrer" }, piece)
      : page.address(piece, mail);
  });

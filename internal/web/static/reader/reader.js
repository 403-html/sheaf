import { GROUPS, size } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el, empty, icon, iconBtn, note, parts, skeleton } from "../base/ui.js";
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
  if (app.current) app.maker = null;
  if (app.compose && $("#draft").dataset.stamp !== "compose") {
    $("#draft").dataset.stamp = "compose";
    $("#draft").replaceChildren(...page.composeView());
    page.showSave();
  }
  if (!app.compose) $("#draft").replaceChildren();
  arrange();
  if (app.maker) {
    if (pane.dataset.stamp !== "maker") {
      pane.dataset.stamp = "maker";
      page.renderMaker();
    }
    return;
  }
  if (!mail) return pane.replaceChildren();
  const row = rowOf(mail.key);
  const unsafe = unsafeMail(mail);
  const content = mail.body;
  const link = mail.unsub ?? content?.unsub;
  const box = mail.group === GROUP.OTHER && folder();
  const role = roleIn(box, mail.account);
  const kind = mail.error ? "error" : !content ? "wait" : content.html ? "html" : "text";
  const stamp = [mail.id, kind, app.images, mail.flagged, mail.seen, mail.group, app.state.rev, look().stars].join();
  if (pane.dataset.stamp === stamp && pane.firstChild) return; // keeps the scroll position
  pane.dataset.stamp = stamp;
  // The same order everywhere: answer, state, sort, move. Delete is always last.
  const plain = mail.group !== GROUP.SPAM && mail.group !== GROUP.OTHER;
  const sent = ["sent", "drafts"].includes(role);
  const tools = el(
    "div",
    { class: "bar tools" },
    el(
      "div",
      { class: "acts-all" },
      parts(
        content &&
          !unsafe && [
            isMine(mail) && iconBtn("copy", tr("send-similar"), page.similar),
            iconBtn("reply", tr("reply"), () => page.reply(false)),
            content.to.length + content.cc.length > 1 && iconBtn("replyall", tr("reply-all"), () => page.reply(true)),
            iconBtn("forward", tr("forward"), page.forward),
          ],
        [
          mail.group !== GROUP.SPAM && [
            starBtn([mail], true),
            iconBtn("unread", tr("mark-unread"), () => {
              const id = mail.id;
              page.close();
              flag([id], true, false);
            }),
          ],
          content?.html &&
            !unsafe &&
            iconBtn(
              "images",
              tr("load-images"),
              () => {
                app.images = !app.images;
                renderRead();
              },
              app.images ? "lit" : "",
            ),
          content && !unsafe && iconBtn("print", tr("print"), printMail),
        ],
        [
          row &&
            GROUPS[mail.group] &&
            mail.group !== GROUP.SINGLE &&
            iconBtn(GROUPS[mail.group], tr("show-group"), () => {
              location.hash = encodeURIComponent("key/" + mail.key);
            }),
          mail.group === GROUP.PEOPLE &&
            !row?.mine &&
            iconBtn("bot", tr("not-person"), (event) => decide(row, "automated", event.target)),
          mail.group === GROUP.SUSPICIOUS &&
            row &&
            iconBtn("ok", tr("sender-ok"), (event) => decide(row, "checked", event.target)),
          plain &&
            sortBtns({
              sender: mail.addr,
              subject: mail.subject,
              group: mail.group,
              why: row?.reasons,
              pat: row?.pattern,
            }),
          mail.group === GROUP.PATTERNS && row && rowActions(row, ["always", "later", "keep"]),
        ],
        [
          link && !content?.bad.length && unsubBtn(mail.id, link, mail.name || mail.addr),
          (mail.group === GROUP.SPAM || (mail.group === GROUP.OTHER && !sent)) &&
            iconBtn("toinbox", tr(mail.group === GROUP.SPAM ? "not-spam" : "move-to-inbox"), () => toInbox([mail.id])),
          mail.group === GROUP.SPAM && sweepBtn(mail.addr, mail.name, mail.subject),
          plain && mail.group !== GROUP.SUSPICIOUS && iconBtn("archive", tr("archive"), () => archive([mail.id])),
          plain && mail.group !== GROUP.PROTECTED && iconBtn("spam", tr("group-spam"), () => toSpam([mail.id])),
          mail.group !== GROUP.OTHER && iconBtn("remove", tr("delete"), () => trash([mail.id])),
        ],
      ),
    ),
    iconBtn("close", tr("close"), () => {
      page.close();
      page.renderList();
    }),
  );
  const good = mail.group === GROUP.SPAM && row?.good;
  const head = el(
    "div",
    { class: "head" },
    el("h2", {}, mail.subject || tr("no-subject")),
    senderView(mail, content),
    factsView(mail, row, box),
    content && detailsView(mail, content, row, box),
    content?.away.length > 0 &&
      note("reply", tr("answers-away", { list: content.away.join(", ") }), unsafe ? "warn" : ""),
    [GROUP.SUSPICIOUS, GROUP.PROTECTED, GROUP.SPAM].includes(mail.group) &&
      row?.reasons.length > 0 &&
      note(
        good ? "ok" : mail.group === GROUP.PROTECTED ? "protected" : "suspicious",
        why(row),
        good ? "good" : mail.group === GROUP.PROTECTED ? "" : "warn",
      ),
    content?.bad.length > 0 && note("suspicious", tr("site-bad", listed(content.bad)), "warn"),
    content?.odd.length > 0 && note("suspicious", tr("site-odd", listed(content.odd))),
    mail.warn && note("suspicious", srv(mail.warn), "warn"),
    threadView(mail),
    content?.files.length > 0 &&
      el(
        "div",
        { class: "files" },
        content.files.map((file, i) => {
          const inner = [
            icon("file"),
            el("span", { class: "cut" }, file.name),
            el("span", { class: "dim num" }, size(file.size)),
          ];
          return unsafe
            ? el("span", { class: "file dim" }, inner)
            : el("a", { class: "file", href: `api/mail/${mail.id}/file/${i}`, download: file.name }, inner);
        }),
      ),
  );
  const body =
    kind === "error"
      ? empty("suspicious", tr("blank-read"), srv(mail.error), [tr("try-again"), () => open(mail)])
      : kind === "wait"
        ? skeleton(WAITING_ROWS)
        : kind === "html"
          ? el("iframe", {
              title: tr("mail-content"),
              sandbox: unsafe ? "" : "allow-popups allow-popups-to-escape-sandbox",
              src: `api/mail/${mail.id}/html${app.images ? "?images" : ""}`,
            })
          : scroll(el("div", { class: "text" }, unsafe ? content.text : links(content.text, mail)));
  pane.replaceChildren(tools, head, body);
}

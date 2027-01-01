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

export function renderRead() {
  const p = $("#read");
  const m = app.current;
  if (app.current) app.maker = null;
  if (app.compose && $("#draft").dataset.stamp !== "compose") {
    $("#draft").dataset.stamp = "compose";
    $("#draft").replaceChildren(...page.composeView());
    page.showSave();
  }
  if (!app.compose) $("#draft").replaceChildren();
  arrange();
  if (app.maker) {
    if (p.dataset.stamp !== "maker") {
      p.dataset.stamp = "maker";
      page.renderMaker();
    }
    return;
  }
  if (!m) return p.replaceChildren();
  const row = rowOf(m.key);
  const unsafe = unsafeMail(m);
  const b = m.body;
  const u = m.unsub ?? b?.unsub;
  const box = m.group === GROUP.OTHER && folder();
  const role = roleIn(box, m.account);
  const kind = m.error ? "error" : !b ? "wait" : b.html ? "html" : "text";
  const stamp = [m.id, kind, app.images, m.flagged, m.seen, m.group, app.state.rev, look().stars].join();
  if (p.dataset.stamp === stamp && p.firstChild) return; // keeps the scroll position
  p.dataset.stamp = stamp;
  // The same order everywhere: answer, state, sort, move. Delete is always last.
  const plain = m.group !== GROUP.SPAM && m.group !== GROUP.OTHER;
  const sent = ["sent", "drafts"].includes(role);
  const tools = el(
    "div",
    { class: "bar tools" },
    el(
      "div",
      { class: "acts-all" },
      parts(
        b &&
          !unsafe && [
            isMine(m) && iconBtn("copy", tr("send-similar"), page.similar),
            iconBtn("reply", tr("reply"), () => page.reply(false)),
            b.to.length + b.cc.length > 1 && iconBtn("replyall", tr("reply-all"), () => page.reply(true)),
            iconBtn("forward", tr("forward"), page.forward),
          ],
        [
          m.group !== GROUP.SPAM && [
            starBtn([m], true),
            iconBtn("unread", tr("mark-unread"), () => {
              const id = m.id;
              page.close();
              flag([id], true, false);
            }),
          ],
          b?.html &&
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
          b && !unsafe && iconBtn("print", tr("print"), printMail),
        ],
        [
          row &&
            GROUPS[m.group] &&
            m.group !== GROUP.SINGLE &&
            iconBtn(GROUPS[m.group], tr("show-group"), () => {
              location.hash = encodeURIComponent("key/" + m.key);
            }),
          m.group === GROUP.PEOPLE &&
            !row?.mine &&
            iconBtn("bot", tr("not-person"), (e) => decide(row, "automated", e.target)),
          m.group === GROUP.SUSPICIOUS &&
            row &&
            iconBtn("ok", tr("sender-ok"), (e) => decide(row, "checked", e.target)),
          plain && sortBtns(m.addr, m.subject, m.group, row?.reasons, row?.pattern),
          m.group === GROUP.PATTERNS && row && rowActions(row, ["always", "later", "keep"]),
        ],
        [
          u && !b?.bad.length && unsubBtn(m.id, u, m.name || m.addr),
          (m.group === GROUP.SPAM || (m.group === GROUP.OTHER && !sent)) &&
            iconBtn("toinbox", tr(m.group === GROUP.SPAM ? "not-spam" : "move-to-inbox"), () => toInbox([m.id])),
          m.group === GROUP.SPAM && sweepBtn(m.addr, m.name, m.subject),
          plain && m.group !== GROUP.SUSPICIOUS && iconBtn("archive", tr("archive"), () => archive([m.id])),
          plain && m.group !== GROUP.PROTECTED && iconBtn("spam", tr("group-spam"), () => toSpam([m.id])),
          m.group !== GROUP.OTHER && iconBtn("remove", tr("delete"), () => trash([m.id])),
        ],
      ),
    ),
    iconBtn("close", tr("close"), () => {
      page.close();
      page.renderList();
    }),
  );
  const good = m.group === GROUP.SPAM && row?.good;
  const head = el(
    "div",
    { class: "head" },
    el("h2", {}, m.subject || tr("no-subject")),
    senderView(m, b),
    factsView(m, row, box),
    b && detailsView(m, b, row, box),
    b?.away.length > 0 && note("reply", tr("answers-away", { list: b.away.join(", ") }), unsafe ? "warn" : ""),
    [GROUP.SUSPICIOUS, GROUP.PROTECTED, GROUP.SPAM].includes(m.group) &&
      row?.reasons.length > 0 &&
      note(
        good ? "ok" : m.group === GROUP.PROTECTED ? "protected" : "suspicious",
        why(row),
        good ? "good" : m.group === GROUP.PROTECTED ? "" : "warn",
      ),
    b?.bad.length > 0 && note("suspicious", tr("site-bad", listed(b.bad)), "warn"),
    b?.odd.length > 0 && note("suspicious", tr("site-odd", listed(b.odd))),
    m.warn && note("suspicious", srv(m.warn), "warn"),
    threadView(m),
    b?.files.length > 0 &&
      el(
        "div",
        { class: "files" },
        b.files.map((f, i) => {
          const inner = [
            icon("file"),
            el("span", { class: "cut" }, f.name),
            el("span", { class: "dim num" }, size(f.size)),
          ];
          return unsafe
            ? el("span", { class: "file dim" }, inner)
            : el("a", { class: "file", href: `api/mail/${m.id}/file/${i}`, download: f.name }, inner);
        }),
      ),
  );
  const body =
    kind === "error"
      ? empty("suspicious", tr("blank-read"), srv(m.error), [tr("try-again"), () => open(m)])
      : kind === "wait"
        ? skeleton(4)
        : kind === "html"
          ? el("iframe", {
              title: tr("mail-content"),
              sandbox: unsafe ? "" : "allow-popups allow-popups-to-escape-sandbox",
              src: `api/mail/${m.id}/html${app.images ? "?images" : ""}`,
            })
          : scroll(el("div", { class: "text" }, unsafe ? b.text : links(b.text, m)));
  p.replaceChildren(tools, head, body);
}

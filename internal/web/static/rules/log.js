import { count1, size, when } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { chip, choice, el, empty, icon, iconBtn, pattern } from "../base/ui.js";
import { api } from "../core/api.js";
import { ask } from "../core/ask.js";
import { holesOf } from "../core/decide.js";
import { bar, scroll } from "../core/frames.js";
import { accName } from "../core/groups.js";
import { wait } from "../core/queue.js";
import { run } from "../core/run.js";
import { dataTable } from "../core/sorting.js";
import { app, page, sum } from "../core/state.js";

async function cleanLog() {
  let days = 30;
  let turn = 0;
  const picks = el("div");
  const about = el("b", { class: "num" });
  const go = () => document.querySelector("dialog.box .textbtn");
  const name = app.account && accName(app.account);
  const show = async () => {
    const mine = ++turn;
    go()?.setAttribute("disabled", "");
    picks.replaceChildren(
      choice(tr("log-clean"), days, [...[30, 7].map((n) => [n, tr("log-older", { n })]), [0, tr("log-all")]], (v) => {
        days = v;
        show().then(() => picks.querySelector("[aria-pressed=true]")?.focus());
      }),
    );
    try {
      const r = await api("log/count", { account: app.account, days });
      if (mine !== turn) return;
      about.textContent = tr("log-count", { entries: r.entries, n: r.mails });
      go()?.toggleAttribute("disabled", !r.entries);
    } catch (e) {
      about.textContent = srv(e.message);
    }
  };
  const asked = ask(
    tr("log-clean") + (name ? ": " + name : ""),
    [picks, about, el("div", {}, tr("log-clean-note"))],
    tr("log-clean-do"),
    () => true,
    true,
  );
  show();
  if (await asked) return run("log/clean", { account: app.account, days }, (r) => tr("log-cleaned", { n: r.entries }));
}
export function log() {
  const bs = app.state.batches.filter((b) => !app.account || b.account === app.account);
  const part = (b) => {
    const at = b.title.indexOf(": ");
    return at < 0 ? [srv(b.title), ""] : [srv(b.title.slice(0, at)), b.title.slice(at + 2)];
  };
  // One mail moved by hand has its real subject here.
  const isPattern = (b) => part(b)[1] && (b.automatic || /(^| )(\*\*?|\?)( |$)/.test(part(b)[1]));
  const did = (b) => (b.to === 3 ? b.folder : tr(["did-archived", "did-deleted", "did-spam"][b.to]));
  return [
    bar(
      tr("undo-log"),
      bs.length > 0 && [
        el(
          "span",
          {
            class: "dim num",
            "aria-label": tr("log-size", { size: size(sum(app.state.logSize)) }),
            title: tr("log-size", { size: size(sum(app.state.logSize)) }),
          },
          size(sum(app.state.logSize)),
        ),
        wait(iconBtn("remove", tr("log-clean"), cleanLog)),
      ],
    ),
    scroll(
      !bs.length
        ? empty("log", tr("log-empty"), tr("blank-log-about"))
        : dataTable("log", {
            label: tr("undo-log"),
            rows: bs,
            cols: [
              {
                at: "lead",
                w: "18px",
                cell: (b) => icon(["", "remove", "spam", "move"][b.to] || (b.automatic ? "always" : "archive")),
              },
              {
                at: "main",
                key: "sender",
                text: tr("col-sender"),
                up: true,
                by: (b) => part(b)[0],
                cell: (b) => el("div", { class: "cut" }, part(b)[0]),
              },
              {
                at: "sub",
                w: "minmax(0, 1.3fr)",
                key: "what",
                text: tr("col-pattern"),
                up: true,
                by: (b) => part(b)[1],
                cell: (b) =>
                  el(
                    "div",
                    { class: "cut dim pat" },
                    isPattern(b) ? pattern(part(b)[1], holesOf(...part(b))) : part(b)[1],
                  ),
              },
              {
                w: "96px",
                key: "did",
                text: tr("col-action"),
                up: true,
                by: did,
                cell: (b) => el("span", { class: "cut", title: did(b) }, did(b)),
              },
              {
                w: "auto",
                key: "account",
                text: tr("account"),
                up: true,
                by: (b) => accName(b.account),
                cell: (b) => chip(accName(b.account), "grey"),
              },
              {
                w: "60px",
                right: true,
                key: "when",
                text: tr("col-when"),
                by: (b) => b.id,
                cell: (b) => el("span", { class: "when num" }, when(b.at)),
              },
              {
                at: "side",
                w: "60px",
                right: true,
                key: "count",
                text: tr("col-mails"),
                by: (b) => b.moved - b.undone,
                cell: (b) => count1(b.moved - b.undone),
              },
              {
                at: "acts",
                w: "36px",
                cell: (b) =>
                  el(
                    "div",
                    { class: "acts" },
                    wait(iconBtn("undo", tr("undo"), () => page.undo([b.id]), "", { disabled: b.moved === b.undone })),
                  ),
              },
            ],
          }),
    ),
  ];
}

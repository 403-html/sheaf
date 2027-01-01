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

// eslint-disable-next-line no-magic-numbers -- the choices in days for the age of an entry
const AGES = [30, 7];
const DID = ["did-archived", "did-deleted", "did-spam"];

async function cleanLog() {
  let [days] = AGES;
  let turn = 0;
  const picks = el("div");
  const about = el("b", { class: "num" });
  const confirmBtn = () => document.querySelector("dialog.box .textbtn");
  const name = app.account && accName(app.account);
  const show = async () => {
    const mine = ++turn;
    confirmBtn()?.setAttribute("disabled", "");
    picks.replaceChildren(
      choice(
        tr("log-clean"),
        days,
        [...AGES.map((age) => [age, tr("log-older", { n: age })]), [0, tr("log-all")]],
        (value) => {
          days = value;
          show().then(() => picks.querySelector("[aria-pressed=true]")?.focus());
        },
      ),
    );
    try {
      const row = await api("log/count", { account: app.account, days });
      if (mine !== turn) return;
      about.textContent = tr("log-count", { entries: row.entries, n: row.mails });
      confirmBtn()?.toggleAttribute("disabled", !row.entries);
    } catch (error) {
      about.textContent = srv(error.message);
    }
  };
  const asked = ask({
    title: tr("log-clean") + (name ? ": " + name : ""),
    body: [picks, about, el("div", {}, tr("log-clean-note"))],
    yes: tr("log-clean-do"),
    danger: true,
  });
  show();
  if (await asked)
    return run("log/clean", { account: app.account, days }, (row) => tr("log-cleaned", { n: row.entries }));
}
export function log() {
  const batches = app.state.batches.filter((batch) => !app.account || batch.account === app.account);
  const part = (batch) => {
    const colon = batch.title.indexOf(": ");
    return colon < 0 ? [srv(batch.title), ""] : [srv(batch.title.slice(0, colon)), batch.title.slice(colon + 2)];
  };
  // One mail moved by hand has its real subject here.
  const isPattern = (batch) => part(batch)[1] && (batch.automatic || /(^| )(\*\*?|\?)( |$)/.test(part(batch)[1]));
  const did = (batch) => (DID[batch.to] ? tr(DID[batch.to]) : batch.folder);
  return [
    bar(
      tr("undo-log"),
      batches.length > 0 && [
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
      !batches.length
        ? empty("log", tr("log-empty"), tr("blank-log-about"))
        : dataTable("log", {
            label: tr("undo-log"),
            rows: batches,
            cols: [
              {
                at: "lead",
                w: "18px",
                cell: (batch) =>
                  icon(["", "remove", "spam", "move"][batch.to] || (batch.automatic ? "always" : "archive")),
              },
              {
                at: "main",
                key: "sender",
                text: tr("col-sender"),
                up: true,
                by: (batch) => part(batch)[0],
                cell: (batch) => el("div", { class: "cut" }, part(batch)[0]),
              },
              {
                at: "sub",
                w: "minmax(0, 1.3fr)",
                key: "what",
                text: tr("col-pattern"),
                up: true,
                by: (batch) => part(batch)[1],
                cell: (batch) =>
                  el(
                    "div",
                    { class: "cut dim pat" },
                    isPattern(batch) ? pattern(part(batch)[1], holesOf(...part(batch))) : part(batch)[1],
                  ),
              },
              {
                w: "96px",
                key: "did",
                text: tr("col-action"),
                up: true,
                by: did,
                cell: (batch) => el("span", { class: "cut", title: did(batch) }, did(batch)),
              },
              {
                w: "auto",
                key: "account",
                text: tr("account"),
                up: true,
                by: (batch) => accName(batch.account),
                cell: (batch) => chip(accName(batch.account), "grey"),
              },
              {
                w: "60px",
                right: true,
                key: "when",
                text: tr("col-when"),
                by: (batch) => batch.id,
                cell: (batch) => el("span", { class: "when num" }, when(batch.at)),
              },
              {
                at: "side",
                w: "60px",
                right: true,
                key: "count",
                text: tr("col-mails"),
                by: (batch) => batch.moved - batch.undone,
                cell: (batch) => count1(batch.moved - batch.undone),
              },
              {
                at: "acts",
                w: "36px",
                cell: (batch) =>
                  el(
                    "div",
                    { class: "acts" },
                    wait(
                      iconBtn("undo", tr("undo"), () => page.undo([batch.id]), {
                        disabled: batch.moved === batch.undone,
                      }),
                    ),
                  ),
              },
            ],
          }),
    ),
  ];
}

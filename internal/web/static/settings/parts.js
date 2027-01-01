import { when } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el } from "../base/ui.js";

// One setting: name on the left, control on the right.
export const option = (name, control, about) =>
  el(
    "div",
    { class: "line option" },
    el("div", {}, el("div", {}, name), about && el("div", { class: "dim" }, about)),
    control,
  );
export const section = (title, ...rows) =>
  el("section", { class: "sect" }, el("h3", {}, title), el("div", { class: "set" }, rows));
// The state of the connection: a colored dot and words.
export const health = (a) =>
  el(
    "span",
    { class: "health " + (a.lastError ? "bad" : a.lastScan ? "good" : "") },
    el("i"),
    el(
      "span",
      { class: "cut" },
      a.lastError ? srv(a.lastError) : a.lastScan ? tr("checked", { at: when(a.lastScan) }) : tr("not-checked"),
    ),
  );

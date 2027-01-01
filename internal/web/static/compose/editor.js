import { MEGABYTE, size } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon, iconBtn, parts, toast } from "../base/ui.js";
import { api } from "../core/api.js";
import { $, app } from "../core/state.js";
import { showSave } from "./compose.js";

const LETTER_BTNS = 3; // bold, italic and link stand apart
const MAX_MB = 20;
const MAX_FILES = MAX_MB * MEGABYTE; // the same limit as on the server
export function addFiles(list) {
  const draft = app.compose;
  const all = [...draft.files, ...[...list].map((file) => ({ file, name: file.name, size: file.size }))];
  if (all.reduce((total, file) => total + file.size, 0) > MAX_FILES) return toast(tr("files-big"), { bad: true });
  draft.files = all;
  renderFiles();
}
export function renderFiles() {
  const draft = app.compose;
  const box = $("#draft .attached");
  box.hidden = !draft.files.length;
  box.replaceChildren(
    ...draft.files.map((file) =>
      el(
        "span",
        { class: "file" },
        icon("file"),
        el("span", { class: "cut" }, file.name),
        el("span", { class: "dim num" }, size(file.size)),
        iconBtn("close", tr("remove-item", { item: file.name }), () => {
          draft.files = draft.files.filter((other) => other !== file);
          renderFiles();
        }),
      ),
    ),
  );
  showSave();
}
// Formatting in the editor. insertText keeps Ctrl + Z.
// Replaces a part of the text, then selects "chosen", or puts the cursor behind the new text.
function put(area, [from, to], text, chosen = [from + text.length]) {
  area.focus();
  area.setSelectionRange(from, to);
  if (!document.execCommand(text ? "insertText" : "delete", false, text)) {
    area.setRangeText(text, from, to);
    area.dispatchEvent(new Event("input"));
  }
  const [start, end = start] = chosen;
  area.setSelectionRange(start, end);
}
// The same button also removes the mark.
function wrap(area, sign) {
  let start = area.selectionStart;
  let end = area.selectionEnd;
  const text = area.value;
  const length = sign.length;
  while (start < end && /\s/.test(text[start])) start++;
  while (end > start && /\s/.test(text[end - 1])) end--;
  const chosen = text.slice(start, end);
  const before = text.slice(0, start).match(/\**$/)[0].length;
  const after = text.slice(end).match(/^\**/)[0].length;
  const all = Math.min(before, after);
  if (length === 2 ? all >= 2 : all % 2)
    return put(area, [start - length, end + length], chosen, [start - length, end - length]);
  // Each line gets its own marks, because a mark ends with the line.
  const marked = chosen.includes("\n")
    ? chosen.replace(/^(\s*(?:[-*>] |\d+\. )?)(\S.*?)(\s*)$/gm, `$1${sign}$2${sign}$3`)
    : sign + chosen + sign;
  if (chosen.includes("\n")) put(area, [start, end], marked, [start, start + marked.length]);
  else put(area, [start, end], marked, [start + length, end + length]);
}
const LINES = { "# ": /^#{1,3} /, "- ": /^[-*] /, "1. ": /^\d+\. /, "> ": /^> ?/ };
const withoutMark = (line) =>
  Object.entries(LINES).reduce((text, [sign, test]) => (sign === "> " ? text : text.replace(test, "")), line);
function lineMark(area, sign) {
  const text = area.value;
  const start = text.lastIndexOf("\n", area.selectionStart - 1) + 1;
  const end = text.indexOf(
    "\n",
    Math.max(
      start,
      area.selectionEnd - (area.selectionEnd > area.selectionStart && text[area.selectionEnd - 1] === "\n"),
    ),
  );
  const stop = end < 0 ? text.length : end;
  const lines = text.slice(start, stop).split("\n");
  const full = lines.filter((line) => line.trim());
  const off = full.length && full.every((line) => LINES[sign].test(line));
  let number = 0;
  const marked = lines
    .map((line) => {
      if (!line.trim() && lines.length > 1) return line;
      if (off) return line.replace(LINES[sign], "");
      return (sign === "1. " ? `${++number}. ` : sign) + (sign === "> " ? line : withoutMark(line));
    })
    .join("\n");
  put(area, [start, stop], marked, [lines.length > 1 ? start : start + marked.length, start + marked.length]);
}
function addLink(area) {
  const start = area.selectionStart;
  const chosen = area.value.slice(start, area.selectionEnd).trim();
  const url = /^https?:\/\/\S+$/.test(chosen);
  const link = url ? `[](${chosen})` : `[${chosen}](https://)`;
  if (url || !chosen) put(area, [start, area.selectionEnd], link, [start + 1]);
  else put(area, [start, area.selectionEnd], link, [start + `[${chosen}](`.length, start + link.length - 1]);
}
// Enter goes on with a list. Enter on an empty item ends it.
function nextItem(event) {
  const area = event.target;
  const cursor = area.selectionStart;
  const from = area.value.lastIndexOf("\n", cursor - 1) + 1;
  const match = area.value.slice(from, cursor).match(/^(\s*)(?:([-*])|(\d+)\.) (.*)$/);
  const [, indent, bullet, number, text] = match ?? [];
  if (!match || event.isComposing || event.shiftKey || cursor !== area.selectionEnd) return;
  if (
    number &&
    text &&
    number !== "1" &&
    !/^\s*\d+\. /.test(
      area.value
        .slice(0, Math.max(0, from - 1))
        .split("\n")
        .pop(),
    )
  )
    return; // a date, such as "30. grudnia"
  event.preventDefault();
  if (text.trim()) put(area, [cursor, cursor], `\n${indent}${bullet ?? +number + 1 + "."} `);
  else put(area, [from, cursor], "");
}
const FORMAT = {
  bold: ["Ctrl + B", (area) => wrap(area, "**")],
  italic: ["Ctrl + I", (area) => wrap(area, "*")],
  chain: ["Ctrl + K", addLink],
  heading: ["", (area) => lineMark(area, "# ")],
  bullets: ["", (area) => lineMark(area, "- ")],
  numbers: ["", (area) => lineMark(area, "1. ")],
  quote: ["", (area) => lineMark(area, "> ")],
};
export function formatBar(draft, text) {
  const previewBox = el("div", { class: "preview text", hidden: true, tabindex: 0, "aria-label": tr("preview") });
  const btn = ([key, [keys, format]]) => iconBtn(key, tr("fmt-" + key) + (keys && `, ${keys}`), () => format(text));
  const btns = Object.entries(FORMAT).map(btn);
  const eye = iconBtn(
    "eye",
    tr("preview"),
    async () => {
      const opens = previewBox.hidden;
      if (opens) {
        try {
          previewBox.innerHTML = await api("preview", { Text: draft.text });
        } catch (error) {
          return toast(srv(error.message), { bad: true });
        }
        for (const account of previewBox.querySelectorAll("a")) {
          account.target = "_blank";
          account.rel = "noopener noreferrer";
        }
      }
      previewBox.hidden = !opens;
      text.hidden = opens;
      eye.classList.toggle("lit", opens);
      eye.setAttribute("aria-pressed", String(opens));
      for (const button of btns) button.disabled = opens;
      if (!opens) text.focus();
    },
    { "aria-pressed": "false" },
  );
  text.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && !event.ctrlKey && !event.metaKey) return nextItem(event);
    const format =
      (event.ctrlKey || event.metaKey) &&
      !event.altKey &&
      !event.shiftKey &&
      { b: "bold", i: "italic", k: "chain" }[event.key.toLowerCase()];
    if (format) {
      event.preventDefault();
      FORMAT[format][1](text);
    }
  });
  return [
    el(
      "div",
      { class: "fmt", role: "toolbar", "aria-label": tr("formatting") },
      parts(btns.slice(0, LETTER_BTNS), btns.slice(LETTER_BTNS)),
      el("span", { class: "grow" }),
      eye,
    ),
    previewBox,
  ];
}

import { size } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { el, icon, iconBtn, parts, toast } from "../base/ui.js";
import { api } from "../core/api.js";
import { $, app } from "../core/state.js";
import { showSave } from "./compose.js";

const MAX_FILES = 20 * 1024 * 1024; // the same limit as on the server
export function addFiles(list) {
  const d = app.compose;
  const all = [...d.files, ...[...list].map((file) => ({ file, name: file.name, size: file.size }))];
  if (all.reduce((n, f) => n + f.size, 0) > MAX_FILES) return toast(tr("files-big"), { bad: true });
  d.files = all;
  renderFiles();
}
export function renderFiles() {
  const d = app.compose;
  const box = $("#draft .attached");
  box.hidden = !d.files.length;
  box.replaceChildren(
    ...d.files.map((f) =>
      el(
        "span",
        { class: "file" },
        icon("file"),
        el("span", { class: "cut" }, f.name),
        el("span", { class: "dim num" }, size(f.size)),
        iconBtn("close", tr("remove-item", { item: f.name }), () => {
          d.files = d.files.filter((x) => x !== f);
          renderFiles();
        }),
      ),
    ),
  );
  showSave();
}
// Formatting in the editor. insertText keeps Ctrl + Z.
function put(t, from, to, s, a = from + s.length, z = a) {
  t.focus();
  t.setSelectionRange(from, to);
  if (!document.execCommand(s ? "insertText" : "delete", false, s)) {
    t.setRangeText(s, from, to);
    t.dispatchEvent(new Event("input"));
  }
  t.setSelectionRange(a, z);
}
// The same button also removes the mark.
function wrap(t, sign) {
  let a = t.selectionStart;
  let z = t.selectionEnd;
  const v = t.value;
  const n = sign.length;
  while (a < z && /\s/.test(v[a])) a++;
  while (z > a && /\s/.test(v[z - 1])) z--;
  const x = v.slice(a, z);
  const before = v.slice(0, a).match(/\**$/)[0].length;
  const after = v.slice(z).match(/^\**/)[0].length;
  const all = Math.min(before, after);
  if (n === 2 ? all >= 2 : all % 2) return put(t, a - n, z + n, x, a - n, z - n);
  // Each line gets its own marks, because a mark ends with the line.
  const s = x.includes("\n")
    ? x.replace(/^(\s*(?:[-*>] |\d+\. )?)(\S.*?)(\s*)$/gm, `$1${sign}$2${sign}$3`)
    : sign + x + sign;
  x.includes("\n") ? put(t, a, z, s, a, a + s.length) : put(t, a, z, s, a + n, z + n);
}
const LINES = { "# ": /^#{1,3} /, "- ": /^[-*] /, "1. ": /^\d+\. /, "> ": /^> ?/ };
function lineMark(t, sign) {
  const v = t.value;
  const a = v.lastIndexOf("\n", t.selectionStart - 1) + 1;
  const end = v.indexOf(
    "\n",
    Math.max(a, t.selectionEnd - (t.selectionEnd > t.selectionStart && v[t.selectionEnd - 1] === "\n")),
  );
  const z = end < 0 ? v.length : end;
  const lines = v.slice(a, z).split("\n");
  const full = lines.filter((l) => l.trim());
  const off = full.length && full.every((l) => LINES[sign].test(l));
  let n = 0;
  const s = lines
    .map((l) => {
      if (!l.trim() && lines.length > 1) return l;
      if (off) return l.replace(LINES[sign], "");
      if (sign !== "> ") for (const [k, re] of Object.entries(LINES)) if (k !== "> ") l = l.replace(re, "");
      return (sign === "1. " ? `${++n}. ` : sign) + l;
    })
    .join("\n");
  put(t, a, z, s, lines.length > 1 ? a : a + s.length, a + s.length);
}
function addLink(t) {
  const a = t.selectionStart;
  const x = t.value.slice(a, t.selectionEnd).trim();
  const url = /^https?:\/\/\S+$/.test(x);
  const s = url ? `[](${x})` : `[${x}](https://)`;
  url || !x ? put(t, a, t.selectionEnd, s, a + 1) : put(t, a, t.selectionEnd, s, a + x.length + 3, a + s.length - 1);
}
// Enter goes on with a list. Enter on an empty item ends it.
function nextItem(e) {
  const t = e.target;
  const at = t.selectionStart;
  const from = t.value.lastIndexOf("\n", at - 1) + 1;
  const m = t.value.slice(from, at).match(/^(\s*)(?:([-*])|(\d+)\.) (.*)$/);
  if (!m || e.isComposing || e.shiftKey || at !== t.selectionEnd) return;
  if (
    m[3] &&
    m[4] &&
    m[3] !== "1" &&
    !/^\s*\d+\. /.test(
      t.value
        .slice(0, Math.max(0, from - 1))
        .split("\n")
        .pop(),
    )
  )
    return; // a date, such as "30. grudnia"
  e.preventDefault();
  m[4].trim() ? put(t, at, at, `\n${m[1]}${m[2] ?? +m[3] + 1 + "."} `) : put(t, from, at, "");
}
const FORMAT = {
  bold: ["Ctrl + B", (t) => wrap(t, "**")],
  italic: ["Ctrl + I", (t) => wrap(t, "*")],
  chain: ["Ctrl + K", addLink],
  heading: ["", (t) => lineMark(t, "# ")],
  bullets: ["", (t) => lineMark(t, "- ")],
  numbers: ["", (t) => lineMark(t, "1. ")],
  quote: ["", (t) => lineMark(t, "> ")],
};
export function formatBar(d, text) {
  const previewBox = el("div", { class: "preview text", hidden: true, tabindex: 0, "aria-label": tr("preview") });
  const btn = ([k, [keys, f]]) => iconBtn(k, tr("fmt-" + k) + (keys && `, ${keys}`), () => f(text));
  const btns = Object.entries(FORMAT).map(btn);
  const eye = iconBtn(
    "eye",
    tr("preview"),
    async () => {
      const on = previewBox.hidden;
      if (on) {
        try {
          previewBox.innerHTML = await api("preview", { Text: d.text });
        } catch (e) {
          return toast(srv(e.message), { bad: true });
        }
        for (const a of previewBox.querySelectorAll("a")) {
          a.target = "_blank";
          a.rel = "noopener noreferrer";
        }
      }
      previewBox.hidden = !on;
      text.hidden = on;
      eye.classList.toggle("lit", on);
      eye.setAttribute("aria-pressed", String(on));
      for (const b of btns) b.disabled = on;
      if (!on) text.focus();
    },
    "",
    { "aria-pressed": "false" },
  );
  text.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) return nextItem(e);
    const f =
      (e.ctrlKey || e.metaKey) &&
      !e.altKey &&
      !e.shiftKey &&
      { b: "bold", i: "italic", k: "chain" }[e.key.toLowerCase()];
    if (f) {
      e.preventDefault();
      FORMAT[f][1](text);
    }
  });
  return [
    el(
      "div",
      { class: "fmt", role: "toolbar", "aria-label": tr("formatting") },
      parts(btns.slice(0, 3), btns.slice(3)),
      el("span", { class: "grow" }),
      eye,
    ),
    previewBox,
  ];
}

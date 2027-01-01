import { dateOf } from "../base/format.js";
import { locale, tr } from "../base/l10n.js";
import { avatar, chip, el, icon, iconBtn, parts, select } from "../base/ui.js";
import { arrange } from "../core/panes.js";
import { app, page } from "../core/state.js";
import { addressInput } from "./address.js";
import { dropCompose, leaveCompose, saveDraft, send, showSave, signAgain } from "./compose.js";
import { addFiles, formatBar, renderFiles } from "./editor.js";

export function composeView() {
  const draft = app.compose;
  const pickFiles = el("input", {
    type: "file",
    multiple: true,
    hidden: true,
    onchange: (event) => {
      addFiles(event.target.files);
      event.target.value = "";
    },
  });
  queueMicrotask(renderFiles);
  return [toolBar(draft, pickFiles), stateLine(draft), writeForm(draft, pickFiles)];
}
function toolBar(draft, pickFiles) {
  const shrink = () => {
    draft.small = true;
    arrange();
    page.renderList();
  };
  const close = async () => {
    if (!(await leaveCompose())) return;
    page.renderList();
    page.renderRead();
  };
  return el(
    "div",
    { class: "bar" },
    writerPick(draft),
    el("span", { class: "grow" }),
    parts([iconBtn("clip", tr("attach"), () => pickFiles.click())], [iconBtn("remove", tr("discard"), dropCompose)]),
    el(
      "button",
      {
        type: "button",
        class: "btn quiet keep",
        onclick: saveDraft,
        "aria-label": tr("leave-save"),
        "data-tip": `${tr("leave-save")}, Ctrl + S`,
      },
      icon("drafts"),
      el("span", {}, tr("leave-save")),
    ),
    el("button", { type: "button", class: "btn send", onclick: send, "data-tip": "Ctrl + Enter" }, tr("send")),
    iconBtn("down", tr("draft-shrink"), shrink, "shrink"),
    iconBtn("close", tr("close"), close),
  );
}
// An answer and a saved draft stay in their account.
const writerPick = (draft) =>
  select({
    label: tr("col-from"),
    cls: "flat writer",
    value: draft.account,
    disabled: !!draft.replyTo || !!draft.draft,
    onchange: (id) => signAgain(draft, id),
    options: app.state.accounts.map((account) => ({
      value: account.id,
      text: account.fromAddr || account.name,
      mark: avatar(account.name, account.name),
    })),
  });
function stateLine(draft) {
  const day = { day: "numeric", month: "long", year: "numeric" };
  const copied = () => tr("copy-of", { date: dateOf(draft.copied).toLocaleDateString(locale(), day) });
  return el(
    "div",
    { class: "state" },
    chip(tr("draft-mark"), "amber"),
    draft.copied && el("span", { class: "copied" }, copied()),
    draft.lost && chip(tr("copy-lost"), "amber"),
    draft.noFiles && chip(tr("copy-files"), "amber"),
    el("span", { class: "saved", role: "status" }),
  );
}
function writeForm(draft, pickFiles) {
  const keep = (event) => {
    draft[event.target.name] = event.target.value;
  };
  const subject = { name: "subject", value: draft.subject, autocomplete: "off", spellcheck: "false", oninput: keep };
  const text = el("textarea", { name: "text", "aria-label": tr("text"), oninput: keep });
  text.value = draft.text;
  const [format, previewBox] = formatBar(draft, text);
  const form = el(
    "form",
    { class: "compose", onsubmit: (event) => event.preventDefault(), oninput: showSave },
    receivers(draft),
    el("label", { class: "to" }, el("span", {}, tr("col-subject")), el("input", subject)),
    el("div", { class: "files attached", hidden: true }),
    format,
    text,
    previewBox,
    pickFiles,
  );
  takeFiles(form);
  return form;
}
// Cc and Bcc stay away until the user needs them.
function receivers(draft) {
  const isOpen = draft.cc || draft.bcc;
  const extra = el("div", { hidden: !isOpen }, addressInput(draft, "cc", "Cc"), addressInput(draft, "bcc", "Bcc"));
  const open = (event) => {
    extra.hidden = false;
    event.target.remove();
    extra.querySelector("input").focus();
  };
  return [
    el(
      "div",
      { class: "to-row" },
      addressInput(draft, "to", tr("to")),
      !isOpen && el("button", { type: "button", class: "dim", onclick: open }, "Cc"),
    ),
    extra,
  ];
}
// Files come in by drag and drop or from the clipboard.
function takeFiles(form) {
  const hasFiles = (event) => event.dataTransfer?.types.includes("Files");
  form.addEventListener("dragover", (event) => {
    if (!hasFiles(event)) return;
    event.preventDefault();
    form.classList.add("drop");
  });
  form.addEventListener("dragleave", (event) => {
    if (!form.contains(event.relatedTarget)) form.classList.remove("drop");
  });
  form.addEventListener("drop", (event) => {
    form.classList.remove("drop");
    if (!hasFiles(event)) return;
    event.preventDefault();
    addFiles(event.dataTransfer.files);
  });
  form.addEventListener("paste", (event) => {
    if (!event.clipboardData.files.length) return;
    event.preventDefault();
    addFiles(event.clipboardData.files);
  });
}

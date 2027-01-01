import { locale, tr } from "../base/l10n.js";
import { avatar, chip, el, icon, iconBtn, parts, select } from "../base/ui.js";
import { arrange } from "../core/panes.js";
import { app, page } from "../core/state.js";
import { addressInput } from "./address.js";
import { dropCompose, leaveCompose, saveDraft, send, showSave, signAgain } from "./compose.js";
import { addFiles, formatBar, renderFiles } from "./editor.js";

export function composeView() {
  const d = app.compose;
  const input = (label, name) =>
    el(
      "label",
      { class: "to" },
      el("span", {}, label),
      el("input", {
        name,
        value: d[name],
        autocomplete: "off",
        spellcheck: "false",
        oninput: (e) => {
          d[name] = e.target.value;
        },
      }),
    );
  const more = d.cc || d.bcc;
  const extra = el("div", { hidden: !more }, addressInput(d, "cc", "Cc"), addressInput(d, "bcc", "Bcc"));
  const from = select({
    label: tr("col-from"),
    cls: "flat writer",
    value: d.account,
    disabled: !!d.replyTo || !!d.draft,
    onchange: (id) => signAgain(d, id),
    options: app.state.accounts.map((a) => ({ value: a.id, text: a.fromAddr || a.name, mark: avatar(a.name, a.name) })),
  });
  const text = el("textarea", {
    name: "text",
    "aria-label": tr("text"),
    oninput: (e) => {
      d.text = e.target.value;
    },
  });
  text.value = d.text;
  const [format, previewBox] = formatBar(d, text);
  const pickFiles = el("input", {
    type: "file",
    multiple: true,
    hidden: true,
    onchange: (e) => {
      addFiles(e.target.files);
      e.target.value = "";
    },
  });
  const dropped = (e) => e.dataTransfer?.types.includes("Files");
  const form = el(
    "form",
    {
      class: "compose",
      onsubmit: (e) => {
        e.preventDefault();
      },
      oninput: showSave,
      ondragover: (e) => {
        if (dropped(e)) {
          e.preventDefault();
          form.classList.add("drop");
        }
      },
      ondragleave: (e) => {
        if (!form.contains(e.relatedTarget)) form.classList.remove("drop");
      },
      ondrop: (e) => {
        form.classList.remove("drop");
        if (dropped(e)) {
          e.preventDefault();
          addFiles(e.dataTransfer.files);
        }
      },
      onpaste: (e) => {
        if (e.clipboardData.files.length) {
          e.preventDefault();
          addFiles(e.clipboardData.files);
        }
      },
    },
    el(
      "div",
      { class: "to-row" },
      addressInput(d, "to", tr("to")),
      !more &&
        el(
          "button",
          {
            type: "button",
            class: "dim",
            onclick: (e) => {
              extra.hidden = false;
              e.target.remove();
              extra.querySelector("input").focus();
            },
          },
          "Cc",
        ),
    ),
    extra,
    input(tr("col-subject"), "subject"),
    el("div", { class: "files attached", hidden: true }),
    format,
    text,
    previewBox,
    pickFiles,
  );
  queueMicrotask(renderFiles);
  return [
    el(
      "div",
      { class: "bar" },
      from,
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
      iconBtn(
        "down",
        tr("draft-shrink"),
        () => {
          d.small = true;
          arrange();
          page.renderList();
        },
        "shrink",
      ),
      iconBtn("close", tr("close"), async () => {
        if (await leaveCompose()) {
          page.renderList();
          page.renderRead();
        }
      }),
    ),
    el(
      "div",
      { class: "state" },
      chip(tr("draft-mark"), "amber"),
      d.copied &&
        el(
          "span",
          { class: "copied" },
          tr("copy-of", {
            date: new Date(d.copied * 1000).toLocaleDateString(locale(), {
              day: "numeric",
              month: "long",
              year: "numeric",
            }),
          }),
        ),
      d.lost && chip(tr("copy-lost"), "amber"),
      d.noFiles && chip(tr("copy-files"), "amber"),
      el("span", { class: "saved", role: "status" }),
    ),
    form,
  ];
}

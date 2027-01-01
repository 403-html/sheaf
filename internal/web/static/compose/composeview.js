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
  const input = (label, name) =>
    el(
      "label",
      { class: "to" },
      el("span", {}, label),
      el("input", {
        name,
        value: draft[name],
        autocomplete: "off",
        spellcheck: "false",
        oninput: (event) => {
          draft[name] = event.target.value;
        },
      }),
    );
  const more = draft.cc || draft.bcc;
  const extra = el("div", { hidden: !more }, addressInput(draft, "cc", "Cc"), addressInput(draft, "bcc", "Bcc"));
  const from = select({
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
  const text = el("textarea", {
    name: "text",
    "aria-label": tr("text"),
    oninput: (event) => {
      draft.text = event.target.value;
    },
  });
  text.value = draft.text;
  const [format, previewBox] = formatBar(draft, text);
  const pickFiles = el("input", {
    type: "file",
    multiple: true,
    hidden: true,
    onchange: (event) => {
      addFiles(event.target.files);
      event.target.value = "";
    },
  });
  const dropped = (event) => event.dataTransfer?.types.includes("Files");
  const form = el(
    "form",
    {
      class: "compose",
      onsubmit: (event) => {
        event.preventDefault();
      },
      oninput: showSave,
      ondragover: (event) => {
        if (dropped(event)) {
          event.preventDefault();
          form.classList.add("drop");
        }
      },
      ondragleave: (event) => {
        if (!form.contains(event.relatedTarget)) form.classList.remove("drop");
      },
      ondrop: (event) => {
        form.classList.remove("drop");
        if (dropped(event)) {
          event.preventDefault();
          addFiles(event.dataTransfer.files);
        }
      },
      onpaste: (event) => {
        if (event.clipboardData.files.length) {
          event.preventDefault();
          addFiles(event.clipboardData.files);
        }
      },
    },
    el(
      "div",
      { class: "to-row" },
      addressInput(draft, "to", tr("to")),
      !more &&
        el(
          "button",
          {
            type: "button",
            class: "dim",
            onclick: (event) => {
              extra.hidden = false;
              event.target.remove();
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
          draft.small = true;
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
      draft.copied &&
        el(
          "span",
          { class: "copied" },
          tr("copy-of", {
            date: dateOf(draft.copied).toLocaleDateString(locale(), {
              day: "numeric",
              month: "long",
              year: "numeric",
            }),
          }),
        ),
      draft.lost && chip(tr("copy-lost"), "amber"),
      draft.noFiles && chip(tr("copy-files"), "amber"),
      el("span", { class: "saved", role: "status" }),
    ),
    form,
  ];
}

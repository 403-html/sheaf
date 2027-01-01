import { tr } from "../base/l10n.js";
import { el, iconBtn } from "../base/ui.js";

// A window with a form. It gives the answer of "read", or null if the user closes it. "yes" is the text of the button.
export function ask({ title, body, yes, read = () => true, danger }) {
  if (document.querySelector("dialog.box")) return Promise.resolve(null);
  return new Promise((done) => {
    let answer = null;
    const accept = () => {
      const value = read();
      if (value === undefined) return;
      answer = value;
      dialog.close();
    };
    // In a warning, Cancel is the main button, and Enter cancels too.
    const stop = el(
      "button",
      { type: danger ? "submit" : "button", class: danger ? "btn" : "btn quiet", onclick: () => dialog.close() },
      tr("cancel"),
    );
    const confirmBtn = el(
      "button",
      { type: danger ? "button" : "submit", class: danger ? "textbtn" : "btn", onclick: danger ? accept : null },
      yes,
    );
    const dialog = el(
      "dialog",
      {
        class: "box",
        "aria-label": title,
        onclose: () => {
          dialog.remove();
          done(answer);
        },
      },
      el(
        "div",
        { class: "bar" },
        el("h1", { class: "cut" }, title),
        el("span", { class: "grow" }),
        iconBtn("close", tr("close"), () => dialog.close()),
      ),
      el(
        "form",
        {
          onsubmit: (event) => {
            event.preventDefault();
            if (danger) dialog.close();
            else accept();
          },
        },
        body,
        el("div", { class: "opt" }, danger ? [confirmBtn, stop] : [stop, confirmBtn]),
      ),
    );
    document.body.append(dialog);
    dialog.showModal();
    (danger ? stop : (dialog.querySelector("input.field") ?? confirmBtn)).focus();
  });
}
export const nameField = (value = "") => {
  const i = el("input", {
    class: "field",
    id: "folder-name",
    required: true,
    maxlength: 60,
    autocomplete: "off",
    "aria-label": tr("folder-name"),
  });
  i.value = value;
  return i;
};

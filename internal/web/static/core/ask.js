import { tr } from "../base/l10n.js";
import { el, iconBtn } from "../base/ui.js";

// A window with a form. It gives the answer of "read", or null if the user closes it.
export function ask(title, body, ok, read, danger) {
  if (document.querySelector("dialog.box")) return Promise.resolve(null);
  return new Promise((done) => {
    let answer = null;
    const accept = () => {
      const v = read();
      if (v === undefined) return;
      answer = v;
      d.close();
    };
    // In a warning, Cancel is the main button, and Enter cancels too.
    const stop = el(
      "button",
      { type: danger ? "submit" : "button", class: danger ? "btn" : "btn quiet", onclick: () => d.close() },
      tr("cancel"),
    );
    const go = el(
      "button",
      { type: danger ? "button" : "submit", class: danger ? "textbtn" : "btn", onclick: danger ? accept : null },
      ok,
    );
    const d = el(
      "dialog",
      {
        class: "box",
        "aria-label": title,
        onclose: () => {
          d.remove();
          done(answer);
        },
      },
      el(
        "div",
        { class: "bar" },
        el("h1", { class: "cut" }, title),
        el("span", { class: "grow" }),
        iconBtn("close", tr("close"), () => d.close()),
      ),
      el(
        "form",
        {
          onsubmit: (e) => {
            e.preventDefault();
            danger ? d.close() : accept();
          },
        },
        body,
        el("div", { class: "opt" }, danger ? [go, stop] : [stop, go]),
      ),
    );
    document.body.append(d);
    d.showModal();
    (danger ? stop : (d.querySelector("input.field") ?? go)).focus();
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

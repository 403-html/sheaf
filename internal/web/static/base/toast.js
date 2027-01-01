import { tr } from "./l10n.js";
import { el, icon, iconBtn } from "./parts.js";

const TOAST_TIME = 3500;
const UNDO_TIME = 9000;
export const toastBox = el("div", { id: "toast", role: "status", hidden: true });
document.body.append(toastBox);
let toastTimer = 0;
// One message at a time. "act" is another button: [text, run]. "time" shows how long the user can still undo, in milliseconds.
export function toast(text, { bad, undo, stay, time, act } = {}) {
  clearTimeout(toastTimer);
  const hide = () => {
    toastBox.hidden = true;
  };
  const textBtn = ([label, run]) =>
    el(
      "button",
      {
        type: "button",
        class: "textbtn",
        onclick: () => {
          hide();
          run();
        },
      },
      label,
    );
  const offered = undo ? [tr("undo"), undo] : act;
  const kind = (bad && "bad") || (stay && "waits") || "";
  toastBox.className = kind;
  toastBox.hidden = !text;
  toastBox.replaceChildren(
    icon({ bad: "suspicious", waits: "clock" }[kind] ?? "ok"),
    el("span", { class: "said" }, text),
    offered ? textBtn(offered) : "",
    iconBtn("close", tr("close"), hide),
    time ? el("i") : "",
  );
  if (time) toastBox.style.setProperty("--time", time + "ms");
  if (!bad && !stay) toastTimer = setTimeout(hide, undo ? UNDO_TIME : TOAST_TIME);
}

import { tr } from "../base/l10n.js";
import { iconBtn, toast } from "../base/ui.js";
import { openOut } from "./links.js";
import { run } from "./run.js";
import { page } from "./state.js";

function unsubscribe(id, u, who, last) {
  if (u.risky && !confirm(tr("unsub-ask", { who }))) return;
  // Open the page inside the click, or the browser blocks it.
  // The page can fail, so the sender stays in the list and its last mail opens too.
  if (u.method === "link") {
    openOut(u.url);
    toast(tr("unsub-finish"));
    return last && page.open(last);
  }
  return left(id);
}
export const left = (id) => run("unsub", { ID: id, Risk: true }, () => tr("unsub-done"));
const METHOD = { post: ["leave", "unsubscribe"], mail: ["leave", "unsub-mail"], link: ["link", "unsub-page"] };
export const unsubBtn = (id, u, who, last) =>
  iconBtn(
    METHOD[u.method][0],
    `${tr(METHOD[u.method][1])}, ${u.host}`,
    () => unsubscribe(id, u, who, last),
    u.risky ? "risk" : "",
  );

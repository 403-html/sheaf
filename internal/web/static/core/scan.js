import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { api } from "./api.js";
import { firstScan } from "./load.js";
import { drain, queuing } from "./queue.js";
import { parse } from "./route.js";
import { app, page } from "./state.js";
import { tell } from "./tell.js";

let again = false;
export async function scan(quiet) {
  if (app.scanning) {
    again ||= quiet === "again";
    return;
  }
  if (!app.state?.accounts.length) return;
  if (queuing()) {
    if (quiet) return void setTimeout(() => scan(quiet), 5000);
    await drain();
    if (app.scanning) return;
  }
  if (!quiet) toast("");
  app.scanning = true;
  app.doing = "";
  page.renderTop();
  if (firstScan()) page.renderList();
  // After a reload, the server joins this call to the running scan.
  let pull = null;
  let said = "";
  let at = 0;
  const step = async () => {
    try {
      const t = await api("progress");
      if (!app.scanning) return;
      if (t) tell(t);
      // Shows the mails that are here, while the rest downloads. A form or an editor stays untouched.
      if (
        pull ||
        t === said ||
        !t.includes(": reading ") ||
        Date.now() - at < 1500 ||
        app.compose ||
        app.maker ||
        ["settings", "rules"].includes(parse().kind)
      )
        return;
      said = t;
      pull = page.refresh();
      try {
        await pull;
      } finally {
        pull = null;
        at = Date.now();
      }
    } catch {}
  };
  const poll = setInterval(step, 700);
  setTimeout(step, 80);
  let text = "";
  let bad = false;
  try {
    const r = await api("scan", {});
    text =
      [
        r.new && tr("done-new", { n: r.new }),
        r.archived && tr("done-archived", { n: r.archived }),
        r.spam && tr("done-spam", { n: r.spam }),
        r.deleted && tr("done-deleted", { n: r.deleted }),
      ]
        .filter(Boolean)
        .join(", ") || (quiet ? "" : tr("no-new"));
    if (r.errors.length && !quiet) {
      text = r.errors.map(srv).join(" ");
      bad = true;
    } // else the note next to the arrows is enough
  } catch (e) {
    if (!quiet) {
      text = srv(e.message);
      bad = true;
    }
  }
  clearInterval(poll);
  app.scanning = false;
  try {
    await pull;
  } catch {}
  try {
    await page.refresh();
  } catch (e) {
    text = srv(e.message);
    bad = true;
  }
  page.renderTop();
  if (text) toast(text, { bad, act: bad ? [tr("try-again"), () => scan()] : null });
  if (again) {
    again = false;
    return scan(true);
  }
}

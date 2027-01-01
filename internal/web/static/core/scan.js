import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { api } from "./api.js";
import { firstScan } from "./load.js";
import { drain, queuing } from "./queue.js";
import { parse } from "./route.js";
import { app, page } from "./state.js";
import { tell } from "./tell.js";

// All in milliseconds.
const QUEUE_WAIT = 5000; // a quiet scan waits for the clicks of the user
const SHOW_EVERY = 1500; // new mails come into the page in steps
const ASK_EVERY = 700;
const ASK_FIRST = 80;

let again = false;
export async function scan(quiet) {
  if (app.scanning) {
    again ||= quiet === "again";
    return;
  }
  if (!app.state?.accounts.length) return;
  if (queuing()) {
    if (quiet) return void setTimeout(() => scan(quiet), QUEUE_WAIT);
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
  let shownAt = 0;
  const step = async () => {
    try {
      const progress = await api("progress");
      if (!app.scanning) return;
      if (progress) tell(progress);
      // Shows the mails that are here, while the rest downloads. A form or an editor stays untouched.
      if (
        pull ||
        progress === said ||
        !progress.includes(": reading ") ||
        Date.now() - shownAt < SHOW_EVERY ||
        app.compose ||
        app.maker ||
        ["settings", "rules"].includes(parse().kind)
      )
        return;
      said = progress;
      pull = page.refresh();
      try {
        await pull;
      } finally {
        pull = null;
        shownAt = Date.now();
      }
    } catch {
      // Only the progress is missing. The scan itself tells an error.
    }
  };
  const poll = setInterval(step, ASK_EVERY);
  setTimeout(step, ASK_FIRST);
  let text = "";
  let bad = false;
  try {
    const result = await api("scan", {});
    text =
      [
        result.new && tr("done-new", { n: result.new }),
        result.archived && tr("done-archived", { n: result.archived }),
        result.spam && tr("done-spam", { n: result.spam }),
        result.deleted && tr("done-deleted", { n: result.deleted }),
      ]
        .filter(Boolean)
        .join(", ") || (quiet ? "" : tr("no-new"));
    if (result.errors.length && !quiet) {
      text = result.errors.map(srv).join(" ");
      bad = true;
    } // else the note next to the arrows is enough
  } catch (error) {
    if (!quiet) {
      text = srv(error.message);
      bad = true;
    }
  }
  clearInterval(poll);
  app.scanning = false;
  try {
    await pull;
  } catch {
    // The refresh below tells it.
  }
  try {
    await page.refresh();
  } catch (error) {
    text = srv(error.message);
    bad = true;
  }
  page.renderTop();
  if (text) toast(text, { bad, act: bad ? [tr("try-again"), () => scan()] : null });
  if (again) {
    again = false;
    return scan(true);
  }
}

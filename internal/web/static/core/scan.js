import { sleep } from "../base/format.js";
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
const NEWS_WAIT = 1500; // more mails often come together
const RETRY_WAIT = 30000;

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
  const progress = new Progress();
  let said = await ask(quiet);
  app.scanning = false;
  await progress.stop();
  try {
    await page.refresh();
  } catch (error) {
    said = { text: srv(error.message), bad: true };
  }
  page.renderTop();
  if (said.text) toast(said.text, { bad: said.bad, act: said.bad ? [tr("try-again"), () => scan()] : null });
  if (again) {
    again = false;
    return scan(true);
  }
}
// After a reload, the server joins this call to the running scan. A quiet scan tells only good news,
// because the note next to the arrows is enough for an error.
async function ask(quiet) {
  try {
    const result = await api("scan", {});
    if (result.errors.length && !quiet) return { text: result.errors.map(srv).join(" "), bad: true };
    const news = ["new", "archived", "spam", "deleted"]
      .filter((what) => result[what])
      .map((what) => tr("done-" + what, { n: result[what] }));
    return { text: news.join(", ") || (quiet ? "" : tr("no-new")), bad: false };
  } catch (error) {
    return { text: quiet ? "" : srv(error.message), bad: !quiet };
  }
}
// Tells what the scan does, and shows the mails that are here while the rest downloads.
class Progress {
  pull = null; // a refresh that runs now
  said = "";
  shownAt = 0;
  timer = setInterval(() => this.step(), ASK_EVERY);
  constructor() {
    setTimeout(() => this.step(), ASK_FIRST);
  }
  async step() {
    try {
      const text = await api("progress");
      if (!app.scanning) return;
      if (text) tell(text);
      if (this.hasMore(text)) await this.show(text);
    } catch {
      // Only the progress is missing. The scan itself tells an error.
    }
  }
  // A form or an editor stays untouched.
  hasMore(text) {
    if (this.pull || text === this.said || !text.includes(": reading ")) return false;
    const isEditing = app.compose || app.maker || ["settings", "rules"].includes(parse().kind);
    return !isEditing && Date.now() - this.shownAt >= SHOW_EVERY;
  }
  async show(text) {
    this.said = text;
    this.pull = page.refresh();
    try {
      await this.pull;
    } finally {
      this.pull = null;
      this.shownAt = Date.now();
    }
  }
  async stop() {
    clearInterval(this.timer);
    try {
      await this.pull;
    } catch {
      // The refresh after the scan tells it.
    }
  }
}
// The server answers when a mail server tells about new mail, and that can take long.
export async function listen() {
  for (let known = -1; ;)
    try {
      const now = await api("news?since=" + known);
      if (known >= 0 && now !== known) {
        await sleep(NEWS_WAIT);
        page.scan("again");
      }
      known = now;
    } catch {
      await sleep(RETRY_WAIT);
    }
}

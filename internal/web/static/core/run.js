import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { api } from "./api.js";
import { sendMarks } from "./marks.js";
import { drain, queuing, stays } from "./queue.js";
import { app, page } from "./state.js";

// Other actions wait until the queue is empty. The body can be a function, because the list can change until then.
// "first" runs before the page loads again, for example to leave a folder that is gone.
export async function run(path, body, done, first) {
  if (queuing()) await drain();
  await sendMarks();
  if (typeof body === "function") body = body();
  app.busy++;
  page.renderTop();
  const last = app.state.batches[0]?.id ?? 0;
  let r;
  let err;
  try {
    r = await api(path, body);
    first?.(r);
  } catch (e) {
    err = e;
  }
  app.busy--;
  try {
    await page.refresh();
  } catch (e) {
    err ??= e;
  }
  page.renderTop();
  if (err || r?.errors?.length) return toast(err ? srv(err.message) : r.errors.map(srv).join(" "), { bad: true });
  const made = app.state.batches.filter((b) => b.id > last && !b.automatic).map((b) => b.id);
  const text = done?.(r);
  if (text) toast(text, { undo: made.length ? () => undo(made) : null });
}
export async function undo(ids) {
  let back = 0;
  let lost = 0;
  let bad = "";
  if (queuing()) await drain();
  app.busy++;
  toast("");
  page.renderTop();
  try {
    for (const r of await api("batch", { steps: ids.map((id) => ({ do: "undo", id })) })) {
      back += r.restored;
      lost += r.missing;
      bad ||= r.errors.map(srv).join(" ");
    }
  } catch (e) {
    toast(srv(e.message), { bad: true });
  } finally {
    app.busy--;
  }
  await page.refresh();
  page.renderTop();
  if (bad) return toast(bad, { bad: true });
  toast(tr("done-back", { n: back }) + (lost ? ", " + tr("done-lost", { n: lost }) : ""), { bad: lost > 0 });
}
const moved = (what) => (r) =>
  r[what]
    ? tr("done-" + what, { n: r[what] }) + (r.skipped ? ", " + tr("done-kept", { n: r.skipped }) : "")
    : tr("none-" + what);
export const archived = (r) =>
  r.locked ? (r.archived ? tr("done-archived", { n: r.archived }) + ". " : "") + stays(r) : moved("archived")(r);
export const deleted = moved("deleted");
export const spammed = moved("spam");

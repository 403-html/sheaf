import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { api } from "./api.js";
import { sendMarks } from "./marks.js";
import { drain, madeSince, queuing, stays } from "./queue.js";
import { app, page } from "./state.js";

// Other actions wait until the queue is empty. The body can be a function, because the list can change until then.
// "first" runs before the page loads again, for example to leave a folder that is gone.
export async function run(path, input, done, first) {
  if (queuing()) await drain();
  await sendMarks();
  const body = typeof input === "function" ? input() : input;
  app.busy++;
  page.renderTop();
  const last = app.state.batches[0]?.id ?? 0;
  const { result, error: failed } = await ask(path, body, first);
  let error = failed;
  app.busy--;
  try {
    await page.refresh();
  } catch (err) {
    error ??= err;
  }
  page.renderTop();
  if (error) return toast(srv(error.message), { bad: true });
  if (result.errors?.length) return toast(result.errors.map(srv).join(" "), { bad: true });
  const made = madeSince(last);
  const text = done?.(result);
  if (text) toast(text, { undo: made.length ? () => undo(made) : null });
}
async function ask(path, body, first) {
  try {
    const result = await api(path, body);
    first?.(result);
    return { result };
  } catch (error) {
    return { error };
  }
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
    for (const answer of await api("batch", { steps: ids.map((id) => ({ do: "undo", id })) })) {
      back += answer.restored;
      lost += answer.missing;
      bad ||= answer.errors.map(srv).join(" ");
    }
  } catch (error) {
    bad = srv(error.message);
  }
  app.busy--;
  try {
    await page.refresh();
  } catch (error) {
    bad ||= srv(error.message);
  }
  page.renderTop();
  if (bad) return toast(bad, { bad: true });
  toast(tr("done-back", { n: back }) + (lost ? ", " + tr("done-lost", { n: lost }) : ""), { bad: lost > 0 });
}
const moved = (what) => (result) =>
  result[what]
    ? tr("done-" + what, { n: result[what] }) + (result.skipped ? ", " + tr("done-kept", { n: result.skipped }) : "")
    : tr("none-" + what);
export const archived = (result) =>
  result.locked
    ? (result.archived ? tr("done-archived", { n: result.archived }) + ". " : "") + stays(result)
    : moved("archived")(result);
export const deleted = moved("deleted");
export const spammed = moved("spam");

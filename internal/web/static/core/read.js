import { tr } from "../base/l10n.js";
import { iconBtn, toast } from "../base/ui.js";
import { flag } from "./marks.js";
import { run } from "./run.js";
import { app } from "./state.js";

export async function readAll(view) {
  let ids;
  await run("read/all", { Account: app.account, ...view }, (result) => {
    ids = result;
  });
  if (ids?.length) toast(tr("done-read", { n: ids.length }), { undo: () => flag(ids, true, false) });
}
export const readBtn = (view) => iconBtn("read", tr("read-all"), () => readAll(view));

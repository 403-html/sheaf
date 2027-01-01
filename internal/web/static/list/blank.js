import { GROUPS, pageOf } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { empty } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { PLACES, ROLES, firstName, kindIcon, kindName } from "../core/groups.js";
import { showPage } from "../core/load.js";
import { folder, goTo, insideAt, parse, searchBox, roleIn } from "../core/route.js";
import { app, page } from "../core/state.js";

// The texts of an empty page have a name. Acts: [text, run].
const say = (id, name, args, ...acts) => empty(name, tr("blank-" + id, args), tr(`blank-${id}-about`, args), ...acts);

export function nothing() {
  return noAnswer() ?? (app.query ? noResult() : noMail());
}
function noAnswer() {
  const mine = app.state.accounts.filter((account) => !app.account || account.id === app.account);
  const dead = mine.filter((account) => !account.lastScan && account.lastError);
  if (!mine.length || dead.length < mine.length) return null;
  const title = tr("no-answer", { n: dead.length, name: dead[0].name });
  return empty("suspicious", title, srv(dead[0].lastError), [tr("try-again"), () => page.scan()]);
}
function noResult() {
  const { kind, arg } = parse();
  if (app.inside.wait && app.inside.at === insideAt()) return say("looking", "search", { q: app.query });
  const isSpam = kind === "g" && arg === String(GROUP.SPAM);
  const clear = () => {
    searchBox.value = "";
    page.search();
  };
  return say(
    isSpam ? "search-spam" : "search",
    "search",
    { q: app.query },
    [tr("search-clear"), clear],
    !isSpam && !folder() && kind !== "unsub" && [tr("blank-in-spam"), goTo(pageOf(GROUP.SPAM))],
  );
}
const goBack = () => {
  location.hash = app.cameFrom || "inbox";
};
const showAll = () => {
  app.account = 0;
  showPage();
};
const KINDS = { unread: "read", starred: "star", unsub: "leave" };
function noMail() {
  const { kind, arg, sub } = parse();
  const box = folder();
  const all = app.account && app.state.accounts.length > 1 && [tr("blank-all"), showAll];
  if (kind === "key") return say("done", "ok", {}, [tr("back"), goBack]);
  if (box) return noMailIn(box, all);
  if (KINDS[kind]) return say(kind, KINDS[kind], {}, all);
  if (sub)
    return say("kind", kindIcon(sub), { name: kindName(sub) }, [
      tr("group-words"),
      () => page.groupItems(sub)[1].run(),
    ]);
  if (kind === "g") return say("g" + arg, GROUPS[arg], {}, all);
  const name = firstName();
  return empty("ok", tr(name ? "blank-inbox-name" : "blank-inbox", { name }), tr("blank-inbox-about"), all);
}
function noMailIn(box, all) {
  const role = roleIn(box);
  return PLACES.includes(role) ? say(role, ROLES[role], {}, box.role && all) : say("folder", "folder");
}

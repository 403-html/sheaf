import { GROUPS, pageOf } from "../base/format.js";
import { srv, tr } from "../base/l10n.js";
import { empty } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { PLACES, ROLES, firstName, kindIcon, kindName } from "../core/groups.js";
import { showPage } from "../core/load.js";
import { folder, goTo, insideAt, parse, searchBox, roleIn } from "../core/route.js";
import { app, page } from "../core/state.js";

export function nothing() {
  const { kind, arg, sub } = parse();
  const box = folder();
  const role = roleIn(box);
  const say = (id, name, args, ...acts) => empty(name, tr("blank-" + id, args), tr(`blank-${id}-about`, args), ...acts);
  const mine = app.state.accounts.filter((account) => !app.account || account.id === app.account);
  const dead = mine.filter((account) => !account.lastScan && account.lastError);
  if (mine.length && dead.length === mine.length)
    return empty("suspicious", tr("no-answer", { n: dead.length, name: dead[0].name }), srv(dead[0].lastError), [
      tr("try-again"),
      () => page.scan(),
    ]);
  if (app.query) {
    if (app.query && app.inside.wait && app.inside.at === insideAt()) return say("looking", "search", { q: app.query });
    const spam = kind === "g" && arg === "7";
    return say(
      spam ? "search-spam" : "search",
      "search",
      { q: app.query },
      [
        tr("search-clear"),
        () => {
          searchBox.value = "";
          page.search();
        },
      ],
      !spam && !box && kind !== "unsub" && [tr("blank-in-spam"), goTo(pageOf(GROUP.SPAM))],
    );
  }
  const all = app.account &&
    app.state.accounts.length > 1 && [
      tr("blank-all"),
      () => {
        app.account = 0;
        showPage();
      },
    ];
  const name = firstName();
  if (kind === "key")
    return say("done", "ok", {}, [
      tr("back"),
      () => {
        location.hash = app.cameFrom || "inbox";
      },
    ]);
  if (box) return PLACES.includes(role) ? say(role, ROLES[role], {}, box.role && all) : say("folder", "folder");
  if (kind === "unread") return say("unread", "read", {}, all);
  if (kind === "starred") return say("starred", "star", {}, all);
  if (kind === "unsub") return say("unsub", "leave", {}, all);
  if (sub)
    return say("kind", kindIcon(sub), { name: kindName(sub) }, [
      tr("group-words"),
      () => page.groupItems(sub)[1].run(),
    ]);
  if (kind === "g") return say("g" + arg, GROUPS[arg], {}, all);
  return empty("ok", tr(name ? "blank-inbox-name" : "blank-inbox", { name }), tr("blank-inbox-about"), all);
}

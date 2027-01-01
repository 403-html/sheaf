// In another language, no page shows an English text of the app.
import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import "../static/search/search.js";
import { LANGS, setLang, tr } from "../static/base/l10n.js";
import { GROUP } from "../static/base/values.js";
import { app, page } from "../static/core/state.js";
import { applyLang } from "../static/frame/language.js";
import { address } from "../static/frame/menus.js";
import { renderSide, renderTop } from "../static/frame/side.js";
import { renderMe } from "../static/frame/status.js";
import { renderList } from "../static/list/list.js";
import { renderRead } from "../static/reader/reader.js";
import { groupItems } from "../static/rules/groupedit.js";
import { log } from "../static/rules/log.js";
import { rules } from "../static/rules/rules.js";
import { settings } from "../static/settings/settings.js";
import { account, builtin, content, group, mail, start, visit } from "./mails.js";
import { server } from "./setup.js";

const texts = async (lang) => {
  const file = await (await fetch(`l10n/${lang}.ftl`)).text();
  return new Map([...file.matchAll(/^([\w-]+) = ([^{}\n]+)$/gm)].map(([, id, text]) => [id, text]));
};
const shown = () =>
  [...document.querySelectorAll("#rail *, #top *, #list *, #read *")].flatMap((node) => [
    node.getAttribute("aria-label"),
    node.title,
    node.placeholder,
    node.dataset.tip,
    ...[...node.childNodes].filter((child) => child.nodeType === Node.TEXT_NODE).map((child) => child.data),
  ]);
beforeEach(async () => {
  Object.assign(page, {
    renderSide,
    renderTop,
    renderList,
    renderRead,
    renderMe,
    address,
    log,
    rules,
    settings,
    groupItems,
  });
  page.visit = page.close = page.mailMenu = page.rowMenu = () => {};
  server.pref = () => null;
  server["folder/all"] = server.unsubs = () => [];
  server["update"] = () => ({});
  const builtins = ["Bank", "Security", "People", "Suspicious", "Starred"].map((name) => builtin(name));
  const rows = [GROUP.SUSPICIOUS, GROUP.PATTERNS, GROUP.MIXED, GROUP.SINGLE, GROUP.PEOPLE, GROUP.SPAM].map((number) =>
    group(number, { 1: 1 }, { key: "k" + number, name: "Anna", sender: "anna@y.example", examples: ["#1"] }),
  );
  rows.push(group(GROUP.PROTECTED, { 1: 1 }, { key: "k2", name: "Anna", reasons: ["Bank"], examples: ["#1"] }));
  start({ sites: { on: false }, builtins, rows, rules: [], accounts: [account(1, "W1"), account(2, "W2")] });
  app.inside = { at: "" };
  page.placeHint = {};
  app.state.prefs.lang = "pl";
  await applyLang();
  return () => setLang("en");
});

test("all pages are in the chosen language", async () => {
  const [english, polish] = [await texts("en"), await texts("pl")];
  const same = new Set(polish.values());
  const wrong = new Set([...english.values()].filter((text) => !same.has(text)));
  const body = content({ to: ["a@y.example"], text: "1" });
  const pages = ["inbox", "unread", "starred", "sent", "rules", "rules/protected", "log", "key/k3"];
  const sheets = ["accounts", "layout", "language", "transfer", "about"].map((tab) => "settings/" + tab);
  const groups = [1, 2, 3, 4, 5, 6, 7].map((number) => "g/" + number);
  for (const place of [...pages, ...sheets, ...groups]) {
    visit(place);
    app.mails = { items: [mail(1, { name: "A1", subject: "#1" })], total: 1 };
    app.current = mail(1, { name: "A1", subject: "#1", body });
    for (const draw of [renderSide, renderTop, renderList, renderRead]) draw();
    assert.deepEqual([...new Set(shown().filter((text) => wrong.has(text?.trim())))], [], place);
  }
});

test("without a choice, the language of the system counts, and English is the last one", async () => {
  const system = vi.spyOn(navigator, "languages", "get").mockReturnValue(["de-DE", "pl-PL", "en"]);
  await setLang();
  assert.equal(document.documentElement.lang, "pl");
  system.mockReturnValue(["de-DE"]);
  await setLang();
  assert.equal(document.documentElement.lang, "en");
  assert.equal(tr("cancel"), "Cancel");
  system.mockRestore();
  assert.deepEqual(Object.keys(LANGS), ["en", "pl"]);
});

test("the fixed parts of the page have a name in the chosen language", () => {
  const label = (selector) => document.querySelector(selector).getAttribute("aria-label");
  assert.deepEqual(["#side", "#foot", "#list", "#read", "#draft", "#split", "#cut", "#q", "#find .wipe"].map(label), [
    "Poczta",
    "Narzędzia",
    "Lista",
    "Wiadomość",
    "Wersja robocza",
    "Szerokość listy",
    "Linia między wiadomością a wersją roboczą",
    "Szukaj",
    "Wyczyść wyszukiwanie",
  ]);
  const tip = (selector) => document.querySelector(selector).dataset.tip;
  assert.deepEqual(["#split", "#cut", "#find .wipe"].map(tip), [
    "Przeciągnij, aby zmienić szerokość. Podwójne kliknięcie przywraca domyślną.",
    "Przeciągnij, aby zmienić rozmiar. Podwójne kliknięcie przywraca domyślny rozmiar i układ.",
    "Wyczyść wyszukiwanie",
  ]);
  assert.equal(document.querySelector("#q").placeholder, "Szukaj");
});

test("a new language draws the open mail, the draft, the hint and the form again", async () => {
  const panes = [document.querySelector("#read"), document.querySelector("#draft")];
  for (const pane of panes) pane.dataset.stamp = "old";
  app.addForm = {};
  page.placeHint = { step: "old" };
  await applyLang();
  assert.deepEqual([...panes.map((pane) => pane.dataset.stamp), page.placeHint.step, app.addForm], ["", "", "", null]);
});

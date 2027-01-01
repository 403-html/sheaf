// Texts come from l10n/<language>.ftl, in the Fluent format of Mozilla.
// A new language needs one new file and one line in LANGS.
import { FluentBundle, FluentResource } from "../fluent/index.js";

export const LANGS = { en: "English", pl: "Polski" };
const DATES = { en: "en-GB", pl: "pl-PL" };
export const num = (value) => value.toLocaleString("en").replaceAll(",", "\u202f");

async function load(lang) {
  const text = await (await fetch(`l10n/${lang}.ftl`)).text();
  const res = new FluentResource(text);
  const bundle = new FluentBundle(lang, {
    useIsolating: false,
    functions: { NUM: ([value]) => num(Number(value?.value ?? 0)) },
  });
  bundle.addResource(res);
  return { bundle, res };
}
const english = await load("en");
const ready = { en: english };
let now = "en";
export const locale = () => DATES[now];
export async function setLang(choice) {
  const lang =
    choice in LANGS
      ? choice
      : (navigator.languages.map((code) => code.slice(0, 2).toLowerCase()).find((code) => code in LANGS) ?? "en");
  try {
    ready[lang] ??= await load(lang);
    now = lang;
  } catch {
    now = "en";
  }
  document.documentElement.lang = now;
}
export function tr(id, args) {
  for (const { bundle } of [ready[now], english]) {
    const message = bundle.getMessage(id);
    if (message?.value) return bundle.formatPattern(message.value, args, []);
  }
  return id;
}

// The server speaks English. Each "srv-" and "kind-" text is also a template to find its translation.
const plain = (text) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
const exact = new Map();
const templates = [];
for (const { id, value } of english.res.body) {
  if (!/^(srv|kind)-/.test(id)) continue;
  if (typeof value === "string") exact.set(value, id);
  else
    templates.push({
      id,
      names: value.filter((piece) => piece.name).map((piece) => piece.name),
      size: value.join("").length,
      re: new RegExp(
        "^" + value.map((piece) => (typeof piece === "string" ? plain(piece) : "(.+?)")).join("") + "$",
        "s",
      ),
    });
}
templates.sort((first, second) => second.names.length - first.names.length || second.size - first.size);
export function srv(text) {
  if (now === "en" || !text) return text;
  if (exact.has(text)) return tr(exact.get(text));
  for (const { id, names, re: test } of templates) {
    const match = test.exec(text);
    if (!match) continue;
    const part = (name, value) => {
      if (name === "why") return srv(value);
      return name === "list" ? value.split(", ").map(srv).join(", ") : value;
    };
    return tr(id, Object.fromEntries(names.map((name, i) => [name, part(name, match[i + 1])])));
  }
  // Joined messages, and messages after a name: "Work: connecting".
  const named = text.indexOf(": ") + 2;
  if (named > 1 && exact.has(text.slice(named))) return text.slice(0, named) + tr(exact.get(text.slice(named)));
  for (const mark of ["\n", ". "]) if (text.includes(mark)) return text.split(mark).map(srv).join(mark);
  const colon = text.indexOf(": ");
  return colon < 0 ? text : text.slice(0, colon + 2) + srv(text.slice(colon + 2));
}

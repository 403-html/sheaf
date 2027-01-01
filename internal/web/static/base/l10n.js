// Texts come from l10n/<language>.ftl, in the Fluent format of Mozilla.
// A new language needs one new file and one line in LANGS.
import { FluentBundle, FluentResource } from "../fluent/index.js";

export const LANGS = { en: "English", pl: "Polski" };
const DATES = { en: "en-GB", pl: "pl-PL" };
export const num = (n) => n.toLocaleString("en").replaceAll(",", "\u202f");

async function load(lang) {
  const text = await (await fetch(`l10n/${lang}.ftl`)).text();
  const res = new FluentResource(text);
  const bundle = new FluentBundle(lang, {
    useIsolating: false,
    functions: { NUM: ([n]) => num(Number(n?.value ?? 0)) },
  });
  bundle.addResource(res);
  return { bundle, res };
}
const en = await load("en");
const ready = { en };
let now = "en";
export const locale = () => DATES[now];
export async function setLang(choice) {
  const lang =
    choice in LANGS
      ? choice
      : (navigator.languages.map((l) => l.slice(0, 2).toLowerCase()).find((l) => l in LANGS) ?? "en");
  try {
    ready[lang] ??= await load(lang);
    now = lang;
  } catch {
    now = "en";
  }
  document.documentElement.lang = now;
}
export function tr(id, args) {
  for (const { bundle } of [ready[now], en]) {
    const m = bundle.getMessage(id);
    if (m?.value) return bundle.formatPattern(m.value, args, []);
  }
  return id;
}

// The server speaks English. Each "srv-" and "kind-" text is also a template to find its translation.
const plain = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
const exact = new Map();
const templates = [];
for (const { id, value } of en.res.body) {
  if (!/^(srv|kind)-/.test(id)) continue;
  if (typeof value === "string") exact.set(value, id);
  else
    templates.push({
      id,
      names: value.filter((p) => p.name).map((p) => p.name),
      size: value.join("").length,
      re: new RegExp("^" + value.map((p) => (typeof p === "string" ? plain(p) : "(.+?)")).join("") + "$", "s"),
    });
}
templates.sort((a, b) => b.names.length - a.names.length || b.size - a.size);
export function srv(text) {
  if (now === "en" || !text) return text;
  if (exact.has(text)) return tr(exact.get(text));
  for (const { id, names, re } of templates) {
    const m = re.exec(text);
    if (!m) continue;
    const part = (name, v) => (name === "why" ? srv(v) : name === "list" ? v.split(", ").map(srv).join(", ") : v);
    return tr(id, Object.fromEntries(names.map((n, i) => [n, part(n, m[i + 1])])));
  }
  // Joined messages, and messages after a name: "Work: connecting".
  const named = text.indexOf(": ") + 2;
  if (named > 1 && exact.has(text.slice(named))) return text.slice(0, named) + tr(exact.get(text.slice(named)));
  for (const s of ["\n", ". "]) if (text.includes(s)) return text.split(s).map(srv).join(s);
  const at = text.indexOf(": ");
  return at < 0 ? text : text.slice(0, at + 2) + srv(text.slice(at + 2));
}

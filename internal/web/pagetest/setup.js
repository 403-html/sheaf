// Lets the code of the page run in Node. There is no screen: an element only keeps its text and its parts.
import { readFile } from "node:fs/promises";

const folder = new URL("../static/", import.meta.url);

// What the server answers, by path. A function gives the answer, or throws if there is no connection.
export const server = {};
globalThis.fetch = async (path) => {
  if (path.startsWith("l10n/")) return new Response(await readFile(new URL(path, folder)));
  const answer = server[path.replace("api/", "")];
  if (!answer) throw new Error("a test must say what the server answers: " + path);
  return Response.json(await answer());
};

// Takes every call and shows nothing, for all parts of the screen that no test needs.
const ghost = new Proxy(function piece() {}, {
  get: (_, name) => {
    if (name === Symbol.toPrimitive) return () => "";
    if (name === Symbol.iterator) return () => [][Symbol.iterator]();
    return name === "then" ? undefined : ghost;
  },
  set: () => true,
  apply: () => ghost,
  construct: () => ghost,
});
const textOf = (kid) => (typeof kid === "string" ? kid : String(kid.textContent));
class Piece {
  kids = [];
  dataset = {};
  hidden = false;
  append(...kids) {
    this.kids.push(...kids);
  }
  replaceChildren(...kids) {
    this.kids = kids;
  }
  get textContent() {
    return this.kids.map(textOf).join("");
  }
  set textContent(text) {
    this.kids = [text];
  }
}
const piece = () => new Proxy(new Piece(), { get: (own, name) => (name in own ? Reflect.get(own, name, own) : ghost) });
globalThis.document = new Proxy(
  { createElement: piece, createElementNS: piece, querySelectorAll: () => [] },
  { get: (own, name) => own[name] ?? ghost },
);
globalThis.location = { hash: "" };
for (const name of ["addEventListener", "matchMedia", "MutationObserver", "ResizeObserver"]) globalThis[name] = ghost;

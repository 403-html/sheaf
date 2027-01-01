// Lets the code of the page run in Node: the texts come from the disk. There is no screen, so only logic is tested here.
import { readFile } from "node:fs/promises";

const folder = new URL("../static/", import.meta.url);

globalThis.fetch = async (path) => {
  if (!path.startsWith("l10n/")) throw new Error("a test must not ask the server: " + path);
  return new Response(await readFile(new URL(path, folder)));
};

// A piece of the screen that takes every call and shows nothing.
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
globalThis.document = ghost;
globalThis.location = { hash: "" };
for (const name of [
  "addEventListener",
  "MutationObserver",
  "matchMedia",
  "ResizeObserver",
  "IntersectionObserver",
  "customElements",
])
  globalThis[name] = ghost;
for (const name of ["HTMLElement", "Element", "Node"]) globalThis[name] = class {};

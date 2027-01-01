// Opens the real page without a browser window. Only the server is not real.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { beforeEach } from "vitest";

const read = (file) => readFileSync(join(import.meta.dirname, "../static", file), "utf8");

// What the server answers, by path. A function gets the request, and gives the answer or throws if there is no connection.
export const server = {};
globalThis.fetch = async (path, { body } = {}) => {
  if (path.startsWith("l10n/")) return new Response(read(path));
  const [name] = path.replace("api/", "").split("?");
  if (!server[name]) throw new Error("a test must say what the server answers: " + path);
  return Response.json((await server[name](typeof body === "string" ? JSON.parse(body) : body)) ?? null);
};
// happy-dom has no popovers. Open or closed does not matter for a test.
for (const name of ["showPopover", "hidePopover"]) HTMLElement.prototype[name] = () => {};
const [, page] = /<body>(.*)<script/s.exec(read("index.html"));
document.body.innerHTML = page;
beforeEach(() => {
  for (const name of Object.keys(server)) delete server[name];
});

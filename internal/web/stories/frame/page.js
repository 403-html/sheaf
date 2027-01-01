// Opens the real page of the app in the frame of a story. Only the server is not real: the story answers.
const real = window.fetch;
for (const kind of ["error", "unhandledrejection"])
  addEventListener(kind, ({ message, reason }) => window.frameElement.problems.push(message ?? String(reason)));
window.fetch = async (path, { body } = {}) => {
  if (!String(path).startsWith("api/")) return real(path);
  const [name, query] = path.slice("api/".length).split("?");
  return Response.json((await window.frameElement.server(name, new URLSearchParams(query), body)) ?? null);
};
const loaded = (link) => new Promise((done) => link.addEventListener("load", done));
(async () => {
  const text = await (await real("/app/index.html")).text();
  const page = new DOMParser().parseFromString(text, "text/html");
  history.replaceState(null, "", "/app/" + location.hash);
  const links = [...page.querySelectorAll("link[rel=stylesheet]")].map((link) => document.importNode(link));
  const ready = links.map(loaded);
  document.head.append(...links);
  await Promise.all(ready);
  document.body.innerHTML = page.body.innerHTML; // its script does not run this way
  await import("/app/main.js");
})();

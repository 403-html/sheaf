import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { app } from "./state.js";

// The window of Sheaf has no tabs and no downloads. The program opens links in the browser and saves files.
const inBrowser = (url) => api("window/open", { URL: url }).catch((e) => toast(srv(e.message), { bad: true }));
export const openOut = (url) =>
  app.state?.window ? inBrowser(url) : window.open(url, "_blank", "noopener,noreferrer");
addEventListener("click", (e) => {
  const a = app.state?.window && e.target.closest?.("a[href]");
  if (!a) return;
  if (a.target === "_blank" || /^mailto:/.test(a.href)) {
    e.preventDefault();
    inBrowser(a.href);
  }
  const file = a.hasAttribute("download") && a.getAttribute("href").match(/^api\/mail\/(\d+)\/file\/(\d+)$/);
  if (file) {
    e.preventDefault();
    api(`window/save/${file[1]}/${file[2]}`, {}).then(
      (name) => toast(tr("saved-file", { name })),
      (x) => toast(srv(x.message), { bad: true }),
    );
  }
});
export const unsafeMail = (m) =>
  m.group === GROUP.SUSPICIOUS || m.group === GROUP.SPAM || !!m.warn || m.body?.bad?.length > 0;

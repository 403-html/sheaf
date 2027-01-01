import { srv, tr } from "../base/l10n.js";
import { toast } from "../base/ui.js";
import { GROUP } from "../base/values.js";
import { api } from "./api.js";
import { app } from "./state.js";

// The window of Sheaf has no tabs and no downloads. The program opens links in the browser and saves files.
const inBrowser = (url) => api("window/open", { URL: url }).catch((error) => toast(srv(error.message), { bad: true }));
export const openOut = (url) =>
  app.state?.window ? inBrowser(url) : window.open(url, "_blank", "noopener,noreferrer");
addEventListener("click", (event) => {
  const link = app.state?.window && event.target.closest?.("a[href]");
  if (!link) return;
  if (link.target === "_blank" || /^mailto:/.test(link.href)) {
    event.preventDefault();
    inBrowser(link.href);
  }
  const file = link.hasAttribute("download") && link.getAttribute("href").match(/^api\/mail\/(\d+)\/file\/(\d+)$/);
  if (file) {
    event.preventDefault();
    api(`window/save/${file[1]}/${file[2]}`, {}).then(
      (name) => toast(tr("saved-file", { name })),
      (error) => toast(srv(error.message), { bad: true }),
    );
  }
});
export const unsafeMail = (mail) =>
  mail.group === GROUP.SUSPICIOUS || mail.group === GROUP.SPAM || !!mail.warn || mail.body?.bad?.length > 0;

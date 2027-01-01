import { srv } from "../base/l10n.js";
import { table, toast } from "../base/ui.js";
import { pref } from "./look.js";
import { $, app, page } from "./state.js";

const SORT = {
  mail: { key: "date" },
  group: { key: "count" },
  protected: { key: "latest" },
  people: { key: "latest" },
  spam: { key: "" },
  unsub: { key: "count" },
  rules: { key: "sender", asc: true },
  log: { key: "when" },
};
export const sortOf = (list) => {
  if (!app.sorts)
    try {
      app.sorts = JSON.parse(app.state.prefs.sorts ?? "{}");
    } catch {
      app.sorts = {};
    }
  return app.sorts[list] ?? SORT[list];
};
export const orderOfList = (list) => (app.query ? (app.seekSorts[list] ?? { key: "" }) : sortOf(list));
export const dataTable = (list, props) =>
  table({
    ...props,
    sort: orderOfList(list),
    onsort: async (order) => {
      if (app.query) app.seekSorts[list] = order;
      else {
        app.sorts[list] = order;
        pref("sorts", JSON.stringify(app.sorts));
      }
      if (list === "mail") {
        app.mails = { items: [], total: app.mails.total };
        try {
          await page.loadMails();
        } catch (error) {
          toast(srv(error.message), { bad: true });
        }
        app.cursor = app.current ? app.mails.items.findIndex((mail) => mail.id === app.current.id) : -1;
      }
      page.renderList();
      $("#list .scroll").scrollTop = 0;
      document.querySelector(`#list [data-sort="${order.key}"]`)?.focus({ preventScroll: true });
    },
  });

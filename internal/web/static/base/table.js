import { tr } from "./l10n.js";
import { el, icon } from "./parts.js";
import { context } from "./popup.js";

// The one table for all lists. A column is:
//   key + text + by(row): sortable header. Only text: plain header. "up": the first click sorts upwards.
//   w: width, right: align right, cell(row, i): content.
//   above(row): new rows. A line with text divides them from the older rows. "pin" moves them to the top.
//   done(row): a new row that needs no line anymore.
//   at: place in a narrow list: "lead", "main", "sub" (second line), "side" or "acts". Without it, the cell hides.
export function table(options) {
  const { label, cols, rows, sort = {}, long, above, pin } = options;
  const lead = cols.filter((column) => column.at === "lead");
  const grid = el(
    "div",
    { class: "table", role: "table", "aria-label": label },
    el(
      "div",
      { class: "th", role: "row" },
      cols.map((column) => head(column, sort, options.onsort)),
    ),
  );
  grid.style.setProperty("--cols", cols.map(widthOf).join(" "));
  grid.style.setProperty("--lead", lead.map((column) => column.w).join(" "));
  grid.style.setProperty("--n", lead.length + 1);
  let all = ordered(rows, cols, sort);
  if (above && pin) all = [...all.filter(above), ...all.filter((old) => !above(old))];
  const make = rowMaker(options);
  if (long) new LongTable(grid, options, all, make);
  else grid.append(...all.map(make));
  return grid;
}
const widthOf = (column) => column.w ?? "minmax(0, 1fr)";
const kind = (column) => `cell${column.right ? " right" : ""}${column.at ? " at-" + column.at : " wide-only"}`;
function head(column, sort, onsort) {
  if (!column.key || !onsort) return el("span", { class: kind(column), role: "columnheader" }, column.text);
  const isOn = sort.key === column.key;
  const asc = isOn ? !sort.asc : !!column.up;
  const order = isOn && (sort.asc ? "ascending" : "descending");
  const arrow = { ascending: "up", descending: "" }[order] ?? "off";
  return el(
    "span",
    { class: kind(column), role: "columnheader", "aria-sort": order || "none" },
    el(
      "button",
      {
        type: "button",
        class: isOn ? "on" : "",
        "data-sort": column.key,
        title: tr(asc ? "sort-up" : "sort-down"),
        onclick: () => onsort({ key: column.key, asc }),
      },
      column.text,
      icon("down", arrow),
    ),
  );
}
function rowMaker({ cols, onrow, onmenu, cls = () => "", long, above, done }) {
  // The line lies on the border of the last new row, so all rows keep the same height.
  const lastNew = (all) => {
    let last = -1;
    for (let i = 0; above && i < all.length && above(all[i]); i++) if (!done?.(all[i])) last = i;
    return last < all.length - 1 ? last : -1;
  };
  return (row, i, all) =>
    el(
      "div",
      {
        class: `row ${cls(row, i)}${onrow ? " click" : ""}`,
        role: "row",
        ...(long && { "aria-rowindex": i + 2 }),
        ...(onrow && { onclick: () => onrow(row, i) }),
        ...(onmenu && { oncontextmenu: (event) => context(event, () => onmenu(row, i)) }),
      },
      cols.map((column) => el("div", { class: kind(column), role: "cell" }, column.cell(row, i))),
      above &&
        i === lastNew(all) &&
        el("div", { class: "recent", "aria-hidden": "true" }, el("span", {}, tr("recent-above"))),
    );
}
// A long table draws only the rows near the visible part. All its rows have the same height.
const SPARE = 15;
const widest = new Map();
class LongTable {
  top = el("div", { class: "gap" });
  end = el("div", { class: "gap" });
  drawn = new Map();
  rowHeight = 0;
  box = null; // what scrolls, known when the table is on the page
  constructor(grid, { label, cols }, rows, make) {
    Object.assign(this, { grid, label, cols, rows, make });
    this.auto = cols.findIndex((column) => column.w === "auto");
    grid.find = (fits) => this.rows.findIndex(fits);
    grid.place = () => this.place();
    grid.goto = (index) => this.goto(index);
    grid.show = (index) => this.show(index);
    grid.grow = (all) => {
      this.rows = all;
      this.draw();
    };
    grid.fit = () => this.fit();
    grid.append(this.top, this.end);
    grid.setAttribute("aria-rowcount", rows.length + 1);
    this.setCols();
    new ResizeObserver(grid.fit).observe(grid);
  }
  headHeight() {
    return this.grid.firstChild.offsetHeight;
  }
  start() {
    const { grid, box } = this;
    return grid.getBoundingClientRect().top - box.getBoundingClientRect().top + box.scrollTop + this.headHeight();
  }
  // The rows that the user can see, and some more.
  range() {
    const { rows, rowHeight, box } = this;
    if (!rowHeight) return [0, Math.min(rows.length, 2 * SPARE)];
    const offset = box.scrollTop - this.start();
    const to = Math.min(rows.length, Math.max(0, Math.ceil((offset + box.clientHeight) / rowHeight)) + SPARE);
    return [Math.max(0, Math.min(to, Math.floor(offset / rowHeight) - SPARE)), to];
  }
  draw() {
    this.grid.setAttribute("aria-rowcount", this.rows.length + 1);
    if (!this.box?.isConnected) return;
    const { drawn, rows, rowHeight } = this;
    const [from, to] = this.range();
    for (const [i, node] of drawn)
      if (i < from || i >= to) {
        node.remove();
        drawn.delete(i);
      }
    let next = this.end;
    for (let i = to - 1; i >= from; i--) {
      if (!drawn.has(i)) {
        drawn.set(i, this.make(rows[i], i, rows));
        this.grid.insertBefore(drawn.get(i), next);
      }
      next = drawn.get(i);
    }
    this.top.style.height = from * rowHeight + "px";
    this.end.style.height = (rows.length - to) * rowHeight + "px";
    this.hold();
  }
  // The width follows the drawn rows. It only grows, so columns do not jump during a scroll.
  hold() {
    const first = this.auto < 0 ? null : this.drawn.values().next().value;
    const wide = first?.children[this.auto].getBoundingClientRect().width ?? 0;
    if (wide <= (widest.get(this.label) ?? 0)) return;
    widest.set(this.label, wide);
    this.setCols();
  }
  setCols() {
    const auto = `minmax(${widest.get(this.label) ?? 0}px, auto)`;
    this.grid.style.setProperty(
      "--cols",
      this.cols.map((column, i) => (i === this.auto ? auto : widthOf(column))).join(" "),
    );
  }
  place() {
    return this.box && this.rowHeight ? (this.box.scrollTop - this.start()) / this.rowHeight : 0;
  }
  goto(index) {
    this.box.scrollTop = index > 0 && this.rowHeight ? this.start() + index * this.rowHeight : 0;
    this.draw();
  }
  show(index) {
    const { box, rowHeight } = this;
    const offset = this.start() + index * rowHeight;
    const above = offset - this.headHeight();
    if (above < box.scrollTop) box.scrollTop = above;
    else if (offset + rowHeight > box.scrollTop + box.clientHeight)
      box.scrollTop = offset + rowHeight - box.clientHeight;
    this.draw();
  }
  fit() {
    if (!this.grid.isConnected) return;
    if (!this.box) {
      this.box = this.grid.parentElement;
      this.box.addEventListener("scroll", () => this.draw(), { passive: true });
      this.draw();
    }
    const now = this.drawn.values().next().value?.getBoundingClientRect().height;
    const place = this.place();
    if (now && now !== this.rowHeight) {
      this.rowHeight = now;
      if (place) this.goto(place);
    }
    this.draw();
  }
}
function ordered(rows, cols, { key, asc }) {
  const valueOf = cols.find((column) => column.key === key)?.by;
  const direction = asc ? 1 : -1;
  if (!valueOf) return rows; // the server did it, or the list has its own order
  return [...rows].sort((first, second) => {
    const one = valueOf(first);
    const two = valueOf(second);
    return direction * (typeof one === "string" ? one.localeCompare(two) : one - two);
  });
}

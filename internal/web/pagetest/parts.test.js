import assert from "node:assert/strict";
import { test } from "vitest";

import { el, pattern } from "../static/base/parts.js";

test("an element leaves out what has no value", () => {
  const node = el("p", { title: "", hidden: true, lang: null, dir: undefined, id: false, onclick: null }, "a", null, [
    "b",
    false,
  ]);
  assert.deepEqual(node.getAttributeNames(), ["title", "hidden"]);
  assert.deepEqual([node.title, node.getAttribute("hidden"), node.textContent], ["", "", "ab"]);
});

test("text of a mail is never HTML", () => {
  const node = el("p", {}, "<b>x</b>");
  assert.equal(node.children.length, 0);
  assert.equal(node.textContent, "<b>x</b>");
});

test("a pattern shows what each changing part is", () => {
  const holes = [{ kind: "text" }, { kind: "number", examples: ["5"] }];
  const view = pattern("** sent order * to **", holes);
  const kinds = [...view.querySelectorAll(".hole")].map((part) => part.textContent);
  assert.deepEqual(kinds, ["text", "number", "text"]);
});

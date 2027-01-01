import assert from "node:assert/strict";
import { test } from "node:test";

import { joined } from "../static/core/load.js";

const mails = (...ids) => ids.map((id) => ({ id }));
const idsOf = (list) => list.items.map((mail) => mail.id);

test("the next part of a list comes after the first one", () => {
  const list = joined(mails(1, 2), { total: 4, items: mails(3, 4) });
  assert.deepEqual(idsOf(list), [1, 2, 3, 4]);
  assert.equal(list.total, 4);
});

test("a mail shows only once when new mail moved the parts", () => {
  const list = joined(mails(1, 2), { total: 5, items: mails(2, 3) });
  assert.deepEqual(idsOf(list), [1, 2, 3]);
  assert.equal(list.total, 5);
});

test("a part without anything new ends the list, so the page stops asking", () => {
  for (const items of [[], mails(1, 2)]) assert.equal(joined(mails(1, 2), { total: 9, items }).total, 2);
});

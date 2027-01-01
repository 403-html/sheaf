import assert from "node:assert/strict";
import { test } from "node:test";

import { flagsOf } from "../static/core/marks.js";
import { stepsOf } from "../static/core/queue.js";

test("clicks that do the same go to the server as one step", () => {
  const first = { do: "archive", ids: [1] };
  const steps = stepsOf([
    { step: first },
    { step: { do: "delete", ids: [2] } },
    { step: { do: "archive", ids: [3, 4] } },
    { step: { do: "decide", key: "a" } },
    { step: { do: "decide", key: "b" } },
  ]);
  assert.deepEqual(steps, [
    { do: "archive", ids: [1, 3, 4] },
    { do: "delete", ids: [2] },
    { do: "decide", key: "a" },
    { do: "decide", key: "b" },
  ]);
  assert.deepEqual(first.ids, [1], "the click itself stays as it was");
});

test("read and star go out as one request for each kind", () => {
  const marks = new Map([
    [1, { seen: true }],
    [2, { seen: true, flagged: false }],
    [3, { seen: false }],
  ]);
  assert.deepEqual(flagsOf(marks), [
    { IDs: [1, 2], Seen: true, On: true },
    { IDs: [3], Seen: true, On: false },
    { IDs: [2], Seen: false, On: false },
  ]);
});

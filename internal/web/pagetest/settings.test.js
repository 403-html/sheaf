import assert from "node:assert/strict";
import { beforeEach, test, vi } from "vitest";

import { look } from "../static/core/look.js";
import { app, page } from "../static/core/state.js";
import { settings } from "../static/settings/settings.js";
import { start } from "./mails.js";
import { server } from "./setup.js";

const show = () => document.querySelector("#list").replaceChildren(...settings("layout"));
const line = (word) => document.querySelector(`#list [data-word="${word}"]`);
beforeEach(() => {
  for (const name of ["render", "renderList", "renderSide", "renderRead", "renderTop"]) page[name] = () => {};
  page.renderList = show;
  page.render = show;
  start({ sites: { on: false }, builtins: [{ name: "Starred" }] });
});

test("the question before spam is on, and the switch turns it off and saves it", async () => {
  let saved = null;
  server.pref = (change) => void (saved = change);
  show();
  assert.equal(line("ask").getAttribute("aria-checked"), "true");
  line("ask").click();
  await vi.waitFor(() => assert.equal(saved?.Name, "look"));
  assert.equal(JSON.parse(saved.Value).ask, false);
  assert.equal(look().ask, false);
  show();
  assert.equal(line("ask").getAttribute("aria-checked"), "false");
  assert.equal(app.state.prefs.look, saved.Value);
});

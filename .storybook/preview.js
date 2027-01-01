import { expect } from "storybook/test";

import "../internal/web/static/tokens.css";
import "../internal/web/static/app.css";
import "./preview.css";

export default {
  globalTypes: {
    theme: {
      description: "Theme",
      toolbar: { title: "Theme", icon: "mirror", items: ["dark", "light"], dynamicTitle: true },
    },
  },
  // An error in the page of a story is a failure too.
  afterEach: ({ canvasElement }) => {
    for (const frame of canvasElement.querySelectorAll("iframe")) expect(frame.problems ?? []).toEqual([]);
  },
  initialGlobals: { theme: "dark" },
  decorators: [
    (story, { globals }) => {
      document.documentElement.dataset.theme = globals.theme;
      return story();
    },
  ],
};

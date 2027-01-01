import path from "node:path";
import { storybookTest } from "@storybook/addon-vitest/vitest-plugin";
import { playwright } from "@vitest/browser-playwright";

process.env.STORYBOOK_DISABLE_TELEMETRY = "1";

// The test server knows only folders, and the icons are one file.
const icons = {
  name: "icons",
  configureServer({ middlewares }) {
    middlewares.use("/icons.svg", (_, answer) => answer.writeHead(302, { Location: "/app/icons.svg" }).end());
  },
};

export default {
  test: {
    projects: [
      "vitest.page.config.js",
      {
        // Each story is a test of its parts in a real browser, with a real layout.
        plugins: [storybookTest({ configDir: path.join(import.meta.dirname, ".storybook") }), icons],
        test: {
          name: "stories",
          browser: {
            enabled: true,
            headless: true,
            screenshotFailures: false,
            provider: playwright(),
            instances: [{ browser: "chromium", viewport: { width: 1280, height: 900 } }],
          },
        },
      },
    ],
  },
};

export default {
  test: {
    environment: "happy-dom", // the page without a browser window: it has no layout
    include: ["internal/web/pagetest/*.test.js"],
    setupFiles: ["internal/web/pagetest/setup.js"],
    restoreMocks: true,
    onConsoleLog: (text) => !text.includes("Iframe page loading is disabled"), // frames stay empty here
  },
};

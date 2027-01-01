// The page without a browser window. The mutation tests use only this part.
export default {
  test: {
    name: "page",
    environment: "happy-dom", // it has no layout
    include: ["internal/web/pagetest/*.test.js"],
    setupFiles: ["internal/web/pagetest/setup.js"],
    restoreMocks: true,
    onConsoleLog: (text) => !text.includes("Iframe page loading is disabled"), // frames stay empty here
  },
};

const PAGE = "../internal/web/static";

export default {
  framework: "@storybook/html-vite",
  stories: ["../internal/web/stories/*.stories.js"],
  addons: ["@storybook/addon-vitest"],
  // The parts ask for their texts and icons next to the page. The stories of a whole page use /app.
  staticDirs: [
    { from: `${PAGE}/l10n`, to: "/l10n" },
    { from: `${PAGE}/icons.svg`, to: "/icons.svg" },
    { from: PAGE, to: "/app" },
    { from: "../internal/web/stories/frame", to: "/frame" },
  ],
  features: { sidebarOnboardingChecklist: false },
  core: { disableTelemetry: true, disableWhatsNewNotifications: true },
};

import js from "@eslint/js";
import globals from "globals";

// Short names that everybody knows: a counter, an identifier, a yes, a target, and the two helpers of each view.
const KNOWN_SHORT_NAMES = ["i", "id", "ok", "to", "el", "tr", "_", "$"];

const readable = {
  "id-length": ["error", { min: 3, properties: "never", exceptions: KNOWN_SHORT_NAMES }],
  "one-var": ["error", "never"],
  "no-nested-ternary": "error",
  "no-sequences": "error",
  "no-unused-expressions": "error",
};
const safe = {
  eqeqeq: ["error", "always", { null: "ignore" }],
  "no-shadow": "error",
  "no-param-reassign": "error",
  "no-var": "error",
  "prefer-const": "error",
  "no-empty": ["error", { allowEmptyCatch: false }],
};
const small = {
  complexity: ["error", 15],
  "max-depth": ["error", 3],
  "max-params": ["error", 4],
  "max-lines-per-function": ["error", { max: 60, skipBlankLines: true, skipComments: true }],
  "max-lines": ["error", { max: 500, skipBlankLines: true, skipComments: true }],
  "no-magic-numbers": ["error", { ignore: [-1, 0, 1, 2], enforceConst: true }],
};

export default [
  { ignores: ["internal/web/static/fluent/", "dist/", "build/", "e2e/out/"] },
  js.configs.recommended,
  { linterOptions: { reportUnusedDisableDirectives: "error" } },
  {
    files: ["internal/web/static/**/*.js"],
    languageOptions: { globals: globals.browser },
    rules: { ...readable, ...safe, ...small },
  },
  // The page with all parts of the design shows made-up numbers.
  { files: ["internal/web/static/design.js"], rules: { "no-magic-numbers": "off" } },
  // Tests may have numbers and long tables of cases.
  {
    files: ["e2e/**/*.mjs", "tools/**/*.mjs", "internal/web/pagetest/*.js"],
    languageOptions: { globals: { ...globals.node, ...globals.browser } },
    rules: { ...readable, ...safe },
  },
];

import js from "@eslint/js";
import globals from "globals";
import tseslint from "typescript-eslint";

export default [
  { ignores: ["dist/**", "node_modules/**", "coverage/**"] },
  { ...js.configs.recommended, files: ["**/*.{mjs,ts}"] },
  ...tseslint.configs.recommended.map((config) => ({
    ...config,
    files: ["src/**/*.ts"],
  })),
  { files: ["**/*.mjs"], languageOptions: { globals: globals.node } },
  { files: ["src/**/*.ts"], languageOptions: { globals: globals.browser } },
  {
    files: ["tests/e2e/**/*.mjs"],
    languageOptions: { globals: { ...globals.node, ...globals.browser } },
  },
];

import { defineConfig } from "blume";

// Every .md page under docs/ is part of the site, except internal material.
// Pages link to each other by site route ([planning](/planning)), never by .md
// path: see "Documentation site" in docs/development.md.
export default defineConfig({
  title: "oneplan",
  description:
    "Plan work in Markdown and synchronize tasks with Yandex Tracker.",
  deployment: {
    base: "/oneplan",
    site: "https://alekzonder.github.io",
  },
  github: {
    owner: "alekzonder",
    repo: "oneplan",
    dir: "docs",
  },
  content: {
    root: ".",
    exclude: ["superpowers/**", "node_modules/**", "dist/**", "**/_*", "**/.*"],
  },
  navigation: {
    sidebar: {
      display: "group",
    },
  },
});

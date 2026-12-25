// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Checks the surface, gradient and color scheme at the page root and both
// nested modes. The expected colors come from the committed palettes.

import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR;
const read = (path) => readFileSync(join(runfiles, path), "utf8");
const css = read(process.env.AFAKT_CSS);

const NEUTRAL = { ocean: "gray", forest: "sand" };
const palettes = new Map(
  process.env.AFAKT_PALETTES.split(" ").map((path) => {
    const [, scale, mode] = path.match(/([a-z]+)\.(light|dark)\.tokens\.json$/);
    return [`${scale}.${mode}`, JSON.parse(read(path)).palette[scale]];
  }),
);
function expected(theme, mode) {
  const scale = NEUTRAL[theme];
  const { hex } = palettes.get(`${scale}.${mode}`)["1"].$value;
  return { css: hex, name: `${scale} 1 ${mode}` };
}

// playwright-core must be the release the pinned browsers belong to.
const core = dirname(
  createRequire(import.meta.url).resolve("playwright-core/package.json"),
);
const { version } = JSON.parse(
  readFileSync(join(core, "package.json"), "utf8"),
);
if (version !== process.env.AFAKT_PLAYWRIGHT_VERSION) {
  console.error(
    `browser_test: playwright-core is ${version}, but afakt_rules_playwright's browsers belong to ${process.env.AFAKT_PLAYWRIGHT_VERSION}; move package.json's pin to it`,
  );
  process.exit(1);
}

const { browsersPath } = await import(
  pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href
);
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(
  process.env.AFAKT_PLAYWRIGHT_BROWSERS,
);
const { chromium } = await import("playwright-core");

async function checkAppearance(page, selector, theme, mode) {
  const want = expected(theme, mode);
  const mismatch = await page.evaluate(
    ({ selector, color, mode }) => {
      const el = document.querySelector(selector);
      el.style.backgroundColor = "var(--smoke-color-surface)";
      el.style.backgroundImage = "var(--smoke-pattern-active)";
      const probe = document.createElement("i");
      probe.style.backgroundColor = color;
      probe.style.backgroundImage = `linear-gradient(${color}, transparent)`;
      document.body.append(probe);
      const style = getComputedStyle(el);
      const literal = getComputedStyle(probe);
      const got = [
        style.backgroundColor,
        style.backgroundImage,
        style.colorScheme,
      ];
      const expected = [literal.backgroundColor, literal.backgroundImage, mode];
      probe.remove();
      return got.every((value, i) => value === expected[i])
        ? ""
        : got.join(", ");
    },
    { selector, color: want.css, mode },
  );
  if (mismatch) {
    failures.push(
      `${selector}, ${theme} ${mode}: got ${mismatch}; expected ${want.name} and its gradient in ${mode}`,
    );
  }
}

const failures = [];
let cells = 0;
const browser = await chromium.launch({ headless: true });
try {
  const page = await browser.newPage();
  for (const scheme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme: scheme });
    for (const theme of [undefined, "ocean", "forest"]) {
      for (const mode of [undefined, "light", "dark"]) {
        const attrs = [
          theme ? `data-theme="${theme}"` : "",
          mode ? `data-mode="${mode}"` : "",
        ].join(" ");
        await page.setContent(
          `<html ${attrs}><head><style>${css}</style></head><body><main data-theme="forest" data-mode="light"></main><main data-theme="forest" data-mode="dark"></main></body></html>`,
        );
        await checkAppearance(page, "html", theme ?? "ocean", mode ?? scheme);
        for (const nestedMode of ["light", "dark"]) {
          await checkAppearance(
            page,
            `main[data-mode="${nestedMode}"]`,
            "forest",
            nestedMode,
          );
        }
        cells += 1;
      }
    }
  }
} finally {
  await browser.close();
}

if (failures.length > 0) {
  console.error(`browser_test:\n  ${failures.join("\n  ")}`);
  process.exit(1);
}
console.log(
  `browser_test: surface, pattern and color scheme match in ${cells} contexts and both nested modes`,
);

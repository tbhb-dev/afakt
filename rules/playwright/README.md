# Playwright rules

Use `playwright_js_test` for a `js_test` that starts the pinned Chromium. It adds the browsers and gives the test their location. The test keeps its own `playwright` in `data`:

```starlark
playwright_js_test(
    name = "page_test",
    data = [
        ":dist",
        ":node_modules/playwright",
    ],
    entry_point = "page.test.mjs",
)
```

Rules use `@afakt_rules_playwright//:chromium`, the pinned headless shell, directly. The `PlaywrightBrowsersInfo` provider describes browser runfiles.

Load public symbols from `@afakt_rules_playwright//:defs.bzl`. From the afakt root, run `bazel test @afakt_rules_playwright//...` for module tests and `bazel test //test/rules:rules_smoke_playwright_e2e_smoke` for consumer tests.

# Playwright rules

Use `@afakt_rules_playwright//:chromium` for the pinned headless shell. The `PlaywrightBrowsersInfo` provider describes browser runfiles.

Load public symbols from `@afakt_rules_playwright//:defs.bzl`.
From the afakt root, run `bazel test @afakt_rules_playwright//...` for module tests
and `bazel test //:rules_smoke_playwright_e2e_smoke` for consumer tests.

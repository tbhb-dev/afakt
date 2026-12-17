# Storybook rules

Use `storybook_build` for a static site, `storybook_dev` for previews and `storybook_test` for browser and accessibility checks in Chromium.

Load public symbols from `@afakt_rules_storybook//:defs.bzl`.
From the afakt root, run `bazel test @afakt_rules_storybook//...` for module tests
and `bazel test //:rules_smoke_storybook_e2e_smoke` for consumer tests.

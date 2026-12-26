# Astro rules

Build static sites with `astro_build`, run diagnostics with `astro_check_test` and preview with `astro_dev`. The consumer supplies Astro through `node_modules`.

Load public symbols from `@afakt_rules_astro//:defs.bzl`. From the afakt root, run `bazel test @afakt_rules_astro//...` for module tests and `bazel test //test/rules:rules_smoke_astro_e2e_smoke` for consumer tests.

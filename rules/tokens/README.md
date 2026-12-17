# Design tokens rules

Validate DTCG inputs with `tokens_test` and generate CSS with `tokens_css`. The Radix helpers supply palette files.

Load public symbols from `@afakt_rules_tokens//:defs.bzl`.
From the afakt root, run `bazel test @afakt_rules_tokens//...` for module tests
and `bazel test //:rules_smoke_tokens_e2e_smoke` for consumer tests.

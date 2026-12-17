# D2 rules

Use `d2_diagrams` to render SVG and PNG files and check them against the committed images and digests.

Load public symbols from `@afakt_rules_d2//:defs.bzl`.
From the afakt root, run `bazel test @afakt_rules_d2//...` for module tests
and `bazel test //:rules_smoke_diagrams_d2_e2e_smoke` for consumer tests.

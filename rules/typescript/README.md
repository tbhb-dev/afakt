# TypeScript rules

Check types with `tsc_test`, run unit tests with `vitest_test` and build with `vite_build`. The bare workspace exercises the minimal setup.

Load public symbols from `@afakt_rules_typescript//:defs.bzl`.
From the afakt root, run `bazel test @afakt_rules_typescript//...` for module tests
and `bazel test //:rules_smoke_typescript_e2e_bare //:rules_smoke_typescript_e2e_smoke` for consumer tests.

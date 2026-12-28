# TypeScript rules

Check types with `tsc_test`, run unit tests with `vitest_test` and build with `vite_build`. The bare workspace exercises the minimal setup.

Check import boundaries with `depcruise_test`. It also passes when a rule stops matching, so give `depcruise_rules_test` the same config and a folder of planted files for each rule. A case passes only when its rule, and no other, refuses it:

```starlark
load("@afakt_rules_typescript//:defs.bzl", "depcruise_rules_test")

depcruise_rules_test(
    name = "boundaries_rules_test",
    srcs = ["tsconfig.json"],
    cases = {"testdata/boundaries/cycle": "no-cycle"},
)
```

A case's folder is laid out like the package, so `testdata/boundaries/cycle/src/a.ts` stands for `src/a.ts`. Keep the planted files out of every other check.

Load public symbols from `@afakt_rules_typescript//:defs.bzl`. From the afakt root, run `bazel test @afakt_rules_typescript//...` for module tests and `bazel test //test/rules:rules_smoke_typescript_e2e_bare //test/rules:rules_smoke_typescript_e2e_smoke` for consumer tests.

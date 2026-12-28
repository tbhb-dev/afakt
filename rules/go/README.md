# Go rules

Use `go_mod_tidy_test` for module consistency, `go_mod_scan_test` for dependency checks and `govulncheck_test` for reachable vulnerabilities. The smoke workspace demonstrates the scanner override and Linux cgo toolchains.

Load public symbols from `@afakt_rules_go//:defs.bzl`. From the afakt root, run `bazel test @afakt_rules_go//...` for module tests and `bazel test //test/rules:rules_smoke_go_e2e_smoke` for consumer tests.

# Rules smoke tests

Run `bazel test //:rules_smoke` at the repository root. Each test copies one
e2e workspace, the shared preset and the modules referenced by local overrides.
It runs `bazel query //...` and `bazel test //...`. The Go workspace also runs
its manual govulncheck proofs. Downloads require network access.

The extension discovers MODULE.bazel files directly in e2e or one level below.
For example, `bazel test //:rules_smoke_python_e2e_single` checks the single
Python project. The nightly workflow reruns the suite without cached results.

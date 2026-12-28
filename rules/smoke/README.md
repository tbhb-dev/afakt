# Rules smoke tests

Run `bazel test //test/rules:rules_smoke` at the repository root. Each test copies one e2e workspace, the shared preset and the modules referenced by local overrides. It leaves out the modules' own tests, linter settings, and pages, because consumers don't read them. Then it runs `bazel query //...` and `bazel test //...`. The Go workspace also runs its manual govulncheck proofs. Downloads require network access.

The extension discovers `MODULE.bazel` files directly in e2e or one level below. `bazel test //test/rules:rules_smoke_python_e2e_single` checks one Python project. In CI, pull requests and the merge queue run the suite in the job `smoke`, and `main` runs it with all other tests.

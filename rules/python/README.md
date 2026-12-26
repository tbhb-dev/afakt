# Python rules

Declare a project with the Python extension and its uv lock. Use `python_library` to group sources and `pytest_test` to run tests. Examples for one project and for a workspace cover both lock layouts.

Load public symbols from `@afakt_rules_python//:defs.bzl`. From the afakt root, run `bazel test @afakt_rules_python//...` for module tests and `bazel test //test/rules:rules_smoke_python_e2e_single //test/rules:rules_smoke_python_e2e_workspace` for consumer tests.

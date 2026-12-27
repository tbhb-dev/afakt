# Storybook rules

Use `storybook_build` for a static site, `storybook_dev` for previews and `storybook_test` for browser and accessibility checks in Chromium.

`srcs` takes files and `js_library` targets, which bring the sources of their dependencies. To test only the stories of one component, call `storybook_test` in its package and set `package` to the Storybook's own package, such as `design`. See `e2e/smoke/react/src/Badge/BUILD.bazel` for an example.

Load public symbols from `@afakt_rules_storybook//:defs.bzl`. From the afakt root, run `bazel test @afakt_rules_storybook//...` for module tests and `bazel test //test/rules:rules_smoke_storybook_e2e_smoke` for consumer tests.

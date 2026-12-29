# D2 rules

Use `d2_diagrams` to render SVG and PNG files and check them against the committed images and digests.

Use `@afakt_rules_d2//:renderer` to draw D2 code from a JavaScript program, such as a site's Markdown plugin. Its files are `render.mjs`, `rasterize.mjs`, and the pinned `d2`, and they have to stay in one folder. `createRenderer` gives each diagram a light and a dark SVG and PNG, named after a hash of everything that shapes them. The default PNG step needs the `sharp` package beside these files. It draws in a thread while the caller goes on, so call `finish()` before you read a PNG.

Load public symbols from `@afakt_rules_d2//:defs.bzl`. From the afakt root, run `bazel test @afakt_rules_d2//...` for module tests and `bazel test //test/rules:rules_smoke_diagrams_d2_e2e_smoke` for consumer tests.

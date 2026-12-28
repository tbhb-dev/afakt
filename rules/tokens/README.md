# Design tokens rules

Check DTCG inputs with `tokens_test` and generate CSS with `tokens_css`. The Radix helpers supply palette files.

`tokens_test` can also keep raw values in the files that you name with `raw_values`, and report a new text color that no contrast entry checks with `contrast_covers`.

`tokens_css` emits sRGB hex colors with six or eight digits and sets `color-scheme` for each mode. In a nested mode, string tokens resolve their CSS custom properties again. A reference with the configured prefix must point to a token.

Use `tokens_values` to write `values.json` and `values.mjs`. Both contain `light` and `dark` maps keyed by token ID, in the order of the source files. Colors are sRGB hex and typography is an object of CSS strings. Modifiers other than `mode_modifier` use their default contexts.

Use `tokens_bundle` to write a standalone `tokens.json` resolver with the input token files embedded. Pass the resulting file as the resolver of `tokens_test` with `srcs = []` to check it on its own.

Load public symbols from `@afakt_rules_tokens//:defs.bzl`. From the afakt root, run `bazel test @afakt_rules_tokens//...` for module tests and `bazel test //test/rules:rules_smoke_tokens_e2e_smoke` for consumer tests.

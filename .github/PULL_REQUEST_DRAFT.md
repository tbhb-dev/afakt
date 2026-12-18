---
base: main
---

# feat(docs): add sidebar breadcrumbs to the title band

## Why

Readers on nested docs pages had no trail back to their section. [tbhb-dev/afakt#225](https://github.com/tbhb-dev/afakt/issues/225) asks for links in the title band.

## Behavior change

The title band shows the current topic when available, each sidebar group, and the current page. Group links lead to the section overview or the first page. The same trail supplies structured data for search engines.

Keyboard users can focus and scroll wide tables on narrow screens.

## Decisions

Starlight requires plugins to register route middleware through `addRouteMiddleware()`. The theme renders the trail in the existing title band and leaves the main column’s title slot empty.

## Verification

`bazel test //docs/... //design:raw_values_test` passed all 12 tests. The theme test checks the nested trail, its links, current page and JSON-LD. It checks layout and runs axe at 390 and 1280 pixels.

`prek run --all-files` passed.

Issue: tbhb-dev/afakt#225

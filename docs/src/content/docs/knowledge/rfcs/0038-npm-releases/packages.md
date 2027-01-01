---
type: RFC Page
title: Package contents
description: Defines the npm package contents and the checks in consumer projects.
x-afakt-id: 01mb9gtytyf9na3867ddefmw7j
generated:
  by: codex/gpt-6
  at: "2027-01-01T20:58:56Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Package contents, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Package contents

At the baseline, only the UI and tokens manifests set `private` to false, and none of the proposed packages has a version. The Bazel packages for the UI and tokens include the TypeScript source closures, and their root exports resolve to `index.ts`. The docs site consumes workspace packages and bundles its examples from those sources with scoped CSS. RFC-0018 keeps generic components in the design system. [Package sources](https://github.com/tbhb-dev/afakt/tree/5da1156c1d9b96ce92da527fcde0344978ea57d8/design/packages), [docs dependencies](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/docs/package.json), [Astro configuration](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/docs/astro.config.mjs), [RFC-0018 web layout](../0018-module-layout/web.md)

## Tarballs

Pack from an explicit list of package names. Use the Bazel targets and manifests to assemble the files for each name, including generated files that the registry consumer needs at install or build time.

| Package | Proposed contents |
| --- | --- |
| `@afakt/ui` | ES modules and declarations with explicit root and component exports, CSS and its assets, and the TypeScript source closure. Export the CSS directly. A component subpath loads only its own dependency tree, so it stays usable where the rest of the UI exceeds the asset budget. Keep React and React DOM as peers. |
| `@afakt/tokens` | ES modules, declarations, generated CSS, values, editor themes, and the TypeScript source closure. Include the font styles and the assets their URLs resolve to, with the applicable font license. |
| `@afakt/starlight-theme` | The theme module, Astro components, style sheet, and helpers. Keep the theme's connection to the generated design tokens. |
| `@afakt/starlight-frontmatter` | The plugin and its generated schema input. Resolve that input relative to the installed package. Use the same lookup in the workspace and remove the repository-relative fallback. |
| `@afakt/starlight-d2` | The diagram modules, Astro component, and the Bazel renderer with its pinned D2 executables for Linux x64 and ARM64. Choose the binary by architecture and document the supported systems and prerequisites. |
| `@afakt/starlight-as-markdown`, `@afakt/starlight-breadcrumbs`, `@afakt/starlight-lightbox`, `@afakt/starlight-links`, `@afakt/starlight-sidebar` | The declared modules and their runtime files, such as middleware, client code, and the lightbox CSS. Document the content structure and plugin options each package needs. |

The npm manifests for UI and tokens resolve JavaScript imports to compiled files since Node refuses to strip types inside `node_modules`. Preserve the scoped workspace example build and keep its files under afakt's control. Astro consumes the files from the Starlight packages when it builds the site. The D2 tarball needs both pinned Linux binaries and their redistribution notices. Declare supported Astro and Starlight versions as peers where needed and verify them against the versions afakt uses. Keep `@afakt/fixtures`, the docs app, tests, examples, unpublished export paths, workspace files, and credentials out of the tarballs. [Node.js TypeScript documentation](https://nodejs.org/api/typescript.html#type-stripping-in-dependencies), [npm manifest reference](https://docs.npmjs.com/cli/v11/configuring-npm/package-json/), and [D2 renderer and binary pins](https://github.com/tbhb-dev/afakt/tree/5da1156c1d9b96ce92da527fcde0344978ea57d8/rules/diagrams/d2)

## First release checks

- Stage each tarball from a file allowlist. Include its manifest, a package README with npm and pnpm install and use examples, and the Apache license. Review every bundled asset for redistribution and include applicable licenses and notices. The repository records a separate license for the token fonts. [Repository licenses](https://github.com/tbhb-dev/afakt/tree/5da1156c1d9b96ce92da527fcde0344978ea57d8/LICENSES), [license inventory](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/REUSE.toml)
- Inspect the actual pack list and check that every export, import, declaration, and asset reference closes over the tarball or a declared dependency. Reject private packages, install scripts, and workspace, file, or link dependencies in the packed manifest. Verify metadata, source repository, and license before signing. [npm scoped package guide](https://docs.npmjs.com/creating-and-publishing-scoped-public-packages/)
- Install the exact tarballs with npm and pnpm in fresh Linux consumer projects outside the checkout. Type-check and build a React app using a component subpath, tokens, fonts, and styles. Build a minimal Astro site that uses the theme and each plugin, including a rendered D2 diagram on both supported Linux architectures and generated frontmatter fields. Check the docs workspace examples too. After publication, repeat the install smoke tests using exact versions from npm once the consumer's cooldown permits them.

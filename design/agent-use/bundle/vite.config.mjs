// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// modules.json lists every module that the output holds something of, style
// sheets included, for check.mjs.
const modules = {
  name: 'modules',
  generateBundle(_, bundle) {
    const ids = Object.values(bundle).flatMap((output) => output.moduleIds ?? [])
    this.emitFile({ type: 'asset', fileName: 'modules.json', source: JSON.stringify(ids, null, 2) })
  },
}

// The entry is the page's module: Vite's native code follows the sandbox's
// links out of it, and then can't place an index.html.
export default { build: { rolldownOptions: { input: 'page.tsx' } }, plugins: [modules] }

// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The glob loader compares a text-only digest before visiting Markdown.
// Save a digest including the rendered filenames so diagram pages revisit
// their dependencies on sync, but unchanged results still skip store writes.
export function withDiagrams(loader) {
  return {
    ...loader,
    load(ctx) {
      const store = {
        ...ctx.store,
        set(entry) {
          if (entry.assetImports?.some(file => /[a-f0-9]{64}-light\.svg$/.test(file))) {
            entry.digest = ctx.generateDigest([entry.digest, entry.assetImports])
          }
          return ctx.store.set(entry)
        },
      }
      return loader.load({ ...ctx, store })
    },
  }
}

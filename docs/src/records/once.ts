// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

/**
 * Makes an index once in a build, for all the pages that read it, and not once for each page.
 * `astro dev` makes it again each time, because the files can change there. No reader may change what it gets.
 */
export function once<T>(make: () => Promise<T>) {
  let made: Promise<T> | undefined
  return () => (import.meta.env.DEV ? make() : (made ??= make()))
}

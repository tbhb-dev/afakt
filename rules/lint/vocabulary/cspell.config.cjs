// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

module.exports = {
  version: "0.2",
  import: process.env.AFAKT_CSPELL_CONFIG ? [process.env.AFAKT_CSPELL_CONFIG] : [],
  // Per-file discovery must not inherit ignores from outside the copied tree.
  stopSearchAt: [process.cwd()],
  dictionaryDefinitions: [
    { name: "afakt-rules", path: "./words.txt", addWords: true },
  ],
  dictionaries: ["afakt-rules"],
  // Ignore only the suffix: the base word must still pass spelling checks.
  ignoreRegExpList: ["/['’]s\\b/g"],
};

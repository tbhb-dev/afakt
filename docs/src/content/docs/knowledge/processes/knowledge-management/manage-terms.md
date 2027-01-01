---
type: Procedure
title: Manage terms
description: How to add, check, change, rename, replace, and retire a term in the knowledge base.
x-afakt-id: 01mb6pkaaaffbrc0ftv052a7ag
x-afakt-procedure-status: draft
generated:
  by: antigravity/gemini-neon
  at: "2026-12-31T18:42:42Z"
x-afakt-relations:
  part-of: [index.md]
x-afakt-paths:
  - docs/cue/term.cue
  - docs/terms.mjs
  - docs/src/content/docs/knowledge/terms/
sidebar:
  order: 2
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Manage terms

A term page defines one word or phrase that afakt uses in a specific way. Each entry is a short Markdown file in `docs/src/content/docs/knowledge/terms/`, and the site builds [Terms](/knowledge/terms/) and [Term drafts](/knowledge/terms/drafts/) directly from those files. This procedure is part of [knowledge management](index.md).

## When to use it

- Docs, code, or an interface introduces a word with an afakt-specific meaning.
- An existing definition turns out to be wrong, stale, or unclear.
- A draft term needs review, or the maintainer confirms it.
- A term needs a new name, a replacement, a split into two concepts, or retirement.

Skip adding a term in these cases:

- **Ordinary software words.** Readers who know software already understand the usual meaning.
- **Outside products without a role in afakt.** Add an outside tool or standard only when it plays a specific part in afakt.
- **Unsettled names in an open design.** Keep a tentative name inside that design until the concept settles.

## What you need

- A clone of the afakt repository.
- The schema in `docs/cue/term.cue` and the [frontmatter guide](../../engineering/guides/frontmatter.md) for the fields.
- The [relations guide](../../engineering/guides/relations.md) for `distinct-from`, `superseded-by`, `alias-of`, and `derived-from`.
- The architecture, process, or RFC pages that show how afakt uses the word.

## Steps

### Add a term

1. Search [Terms](/knowledge/terms/) for the word and for other words with the same meaning. If an entry already covers that meaning, add the new wording under `x-afakt-synonyms` with `status: admitted` or `deprecated`, and stop there.
2. Pick the singular noun form in lowercase unless the word is a proper name or an initialism. Create `<slug>.md` in `docs/src/content/docs/knowledge/terms/` so the filename matches the slug of `title`. `terms.mjs` reserves `index.md` and `drafts.md`.
3. Run `bazelisk run //cmd/af-next -- kb generate-id` and paste the result into `x-afakt-id`. Record `generated` with `by` and `at`, and omit `updated` because the site reads dates from Git.
4. Write `description` as one plain-text sentence ending with a period. Leave out Markdown syntax and keep it at most 300 characters. State what the thing is and what sets it apart. Below the frontmatter, add concise context without repeating `description` verbatim and without a top-level `#` heading.
5. Choose one or more areas for `tags` from `#TermArea` in `docs/cue/term.cue`. When a term starts a new area, add that area in alphabetical order to `#TermArea` in the same pull request, along with any test fixtures that mirror the closed list.
6. If two terms are easy to mix up, list the other file under `distinct-from` in `x-afakt-relations` on one page only. Link that page in the body and explain how the two differ. The site shows the comparison on both pages.
7. If the word is also ordinary English and more than about one use in ten means something else, set `x-afakt-everyday-word: true`. The site then shows its card only where an author links the term.
8. Set `x-afakt-term-status` to `draft`. The pull request merges with the term as a draft, and the term appears on [Term drafts](/knowledge/terms/drafts/) until the maintainer confirms it.
9. For an initialism or acronym, create a `Term Alias` page in `docs/src/content/docs/knowledge/terms/` with its own `x-afakt-id`, `x-afakt-alias-kind: initialism` or `acronym`, `x-afakt-term-alias-status: draft`, and `alias-of: [<term>.md]` under `x-afakt-relations`. Give it one paragraph with no headings, whose plain text matches `description` and links only to that term.
10. Run the [checks](#check-a-term) and open a pull request.

### Check a term

Run the automated checks after every edit to a term, an alias, or `docs/cue/term.cue`:

```sh
bazelisk test //docs:kb_check_test //docs:terms_test //docs:records_test //docs:links_test
bazelisk test //:vale_test //:cspell_test
```

When a change adds an area to `#TermArea` and updates the `kbcue` test data, run both `kbcue` test targets too:

```sh
bazelisk test //internal/adapter/outbound/kbcue:kbcue_test //internal/modules/knowledge/internal/adapters/kbcue:kbcue_test
```

An agent that didn't write the term reviews the draft and reports what needs work:

1. Compare `description` and the body against the architecture, process, or code pages that use the word.
2. Confirm that no other term covers the same concept and that no other page keeps a conflicting definition.
3. Verify that `tags`, `x-afakt-synonyms`, `distinct-from`, and any `Term Alias` pages match how the docs use the word.
4. Report what needs revision, or confirm that the draft is ready to merge. Leave `x-afakt-term-status` and any non-retired `x-afakt-term-alias-status` as `draft`.

The pull request merges with the term as a draft. Afterward, the maintainer finds it on [Term drafts](/knowledge/terms/drafts/) and sets `x-afakt-term-status` (and any matching alias status) to `approved` once confirmed.

### Change a term

1. Decide whether the new wording still describes the same concept. If the concept itself changed, follow [Replace or split a term](#replace-or-split-a-term).
2. Edit `description`, the body, `tags`, or relations. Leave `x-afakt-id`, `generated`, and any existing `updated` field alone.
3. Search `docs/` for links and mentions of the term, and update passages that relied on the old meaning.
4. Set `x-afakt-term-status` back to `draft` for review and maintainer confirmation on [Term drafts](/knowledge/terms/drafts/) when a change alters the meaning of an approved term, though fixes to spelling or links don't need that.
5. Run the [checks](#check-a-term).

### Rename a term

1. Move the file to match the new `title` slug and keep the existing `x-afakt-id`, because the ID stays with the concept.
2. At the old filename, add a `Term Alias` page with a new `x-afakt-id`, `x-afakt-alias-kind: former-name`, `x-afakt-term-alias-status: retired`, and `alias-of: [<new-file>.md]` under `x-afakt-relations`. Give it a single-paragraph body matching `description` that links only to the renamed file.
3. Point the term's other `Term Alias` pages, plus any `distinct-from` or `superseded-by` links in sibling term files, to the new filename.
4. Update wording and links across the docs to use the new name, then run the [checks](#check-a-term).

### Replace or split a term

To replace or merge a term:

1. Add the replacement term if it doesn't exist yet.
2. On the old term, set `x-afakt-term-status` to `retired`, add `superseded-by: [<new-file>.md]` under `x-afakt-relations`, and explain why in the body. Both files keep the IDs they already have.
3. Retire the old term's initialism and acronym alias pages too, adding `superseded-by` to a live alias when one replaces it.
4. Replace the old word across the docs, then run the [checks](#check-a-term).

To split a term that covers two concepts:

1. Keep or rename the existing page for its primary meaning, preserving its `x-afakt-id`.
2. Add a new term page with a fresh `x-afakt-id` for the second meaning.
3. List one page under `distinct-from` on the other, link them in the body, and explain how the two differ.

### Retire a term

1. Change `x-afakt-term-status` to `retired` and explain why in the body. Leave the file in place so existing links still work.
2. Set `x-afakt-term-alias-status` to `retired` on every initialism or acronym alias page that points to it, because `terms_test` requires retirement to match.
3. Update the docs so new text stops using the retired word except where a page explains its retirement, then run the [checks](#check-a-term).

## Done when

- `bazelisk test //docs:kb_check_test //docs:terms_test //docs:records_test //docs:links_test` passes, along with `//:vale_test`, `//:cspell_test`, and both `kbcue` test targets when `#TermArea` changed.
- The term appears in [Terms](/knowledge/terms/) (and on [Term drafts](/knowledge/terms/drafts/) while in `draft`), and search finds it by its title, aliases, and synonyms.
- No other page keeps a second, conflicting definition of the same word.
- Docs stop using retired or former names outside pages that explain them.

## When to stop and ask

- **You can't tell whether words share a meaning, or whether one word covers more than one concept.** Ask in the pull request and leave the term in `draft` until reviewers settle it.
- **A rename changes a command, setting, API field, or interface label.** Ask the maintainer first, because that affects users.
- **Pages disagree about what a word means, or a new area belongs in `#TermArea`.** Record the conflict or the new area in the pull request so reviewers can confirm it.

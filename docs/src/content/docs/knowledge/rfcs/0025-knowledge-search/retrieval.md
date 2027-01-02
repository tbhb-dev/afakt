---
type: RFC Page
title: Search results and saved answers
description: Describes search inputs, result origins, worktree coverage, fallback, and saved answers.
x-afakt-id: 01mb75esf4fs5ss2ah923mrs67
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T22:50:00Z"
tags: [knowledge-base, search, agents]
sidebar: {label: Results, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Search results and saved answers

## Files and freshness

**Proposed.** Select one repository and one set of files per invocation. By default, use files on disk on Linux, macOS, and Windows, including tracked files and new files allowed by the repository's ignore rules. A staged edit appears only if it's on disk. `--at COMMIT` selects that commit's files for assembly. Show the base commit and mark results from local edits.

Use repository-relative paths with `/` in results and accept native separators on input. Preserve Git's path spelling and case. Match and quote text the same way with CRLF or LF, and cite one-based line ranges in the selected file. Blob IDs identify the original bytes. An edit after file selection belongs to the next answer.

Each worktree has its own text index in the user's private cache. Its first search builds the index from all eligible pages and reports the elapsed time. That build is unmeasured at today's page count. Later searches read only changed pages and remove deleted entries before answering. Replace obsolete index data when the format changes. A field-only `af kb query` keeps path order. A query with text applies field filters before ranking.

## Assembly and ranking

**Proposed.** Follow today's recorded links from the paths and IDs the task names. Return all binding items first, then all other linked items. Cite the starting point or prior item and the relation and direction that led to each. Report missing coverage and broken targets. Formal relations come from `x-afakt-relations`.

Use the caller's task text, or the titles of the starting pages and the names of files added, edited, deleted, or renamed since `HEAD` in the selected worktree. This includes new files allowed by the ignore rules. If there are no search words, say that assembly searched nothing.

Rank titles, descriptions, headings, and prose with local full-text search. Remove duplicates by permanent ID, or by path for pages without an ID. Skip pages already in the answer and add up to five matches, highest rank first. Break ties by permanent ID, then path. Show each match's title, path, page type and heading or line range, and quote up to 500 bytes of UTF-8 text. Cite the permanent ID when present and the selected commit or changed file's blob ID. A match alone gives a page no binding force.

If the caller limits the total answer size, drop search passages from lowest rank up, then search results in the same order, then linked items. Record omissions. If binding items alone exceed the limit, say so and return them in full.

## Fallback

**Proposed.** Local text search works offline.

When the command can't refresh the local index, label the grep fallback and give its cause. Use the search terms from the text engine's tokenizer as literals and scan the same files with the same filters. Order pages by number of distinct terms matched, highest first, then by path. Apply the same result and passage limits. The new `af kb grep` command scans without an index and gives path, line, and match for a literal term or pattern.

## Saved answer

**Proposed.** The manifest records the task text, starting points, limits, base commit, changed files' blob IDs, deletions, and the versions of `af` and the text engine. It includes the ordered answer, excerpts, sources, omissions, and any fallback with their reasons. Test that a search of a pinned commit using the recorded inputs and versions gives the same answer. Leave the uncommitted files in the worktree without saving a separate copy.

The private index can hold uncommitted text. Every `af kb assemble` or `af kb query` run removes indexes for vanished worktrees and saved answers after 14 days. The index and saved answers stay out of server storage and shared logs. Mark found passages as quoted source material in the answer and manifest. Briefs treat them as data with no instruction authority.

After approval, document search behavior in the architecture, command reference, and knowledge management process.

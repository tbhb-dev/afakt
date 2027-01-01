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

Each `af kb assemble` or text query refreshes its local index against the selected files, including additions, renames, and deletions, before searching. Replace obsolete index data when the format changes. A field-only `af kb query` keeps path order. A query with text applies field filters before ranking.

## Assembly and ranking

**Proposed.** Follow today's recorded links from the paths and IDs the task names. Give binding items first, then other linked items. Cite the starting point or prior item and the relation and direction that led to each. Report missing coverage and broken targets. Formal relations come from `x-afakt-relations`.

Rank titles, descriptions, headings, and prose with local full-text search. Remove duplicates by permanent ID, or by path for pages without an ID. Skip pages already in the answer and add up to five matches, highest rank first. Break ties by permanent ID, then path. Show the rank, heading or line range, and page type, including Requirement or Rules. A match alone gives a page no binding force.

RFC 0039 compares text, semantic and combined rankings, the effect of recorded links on retrieval, and ways of showing connections.

Cite each excerpt with its permanent ID when present, path, and selected commit or changed file's blob ID. Apply the answer limit after removing duplicates. Drop the lowest search hits first, then linked items. If binding excerpts still exceed the limit, keep their IDs and titles and report the missing excerpts. If even those references exceed the limit, report a budget failure with the binding references.

## Fallback

**Proposed.** Offline, local text search gives the answer. Later, when search uses embeddings, report incomplete coverage. Use text alone if the service or query vector is unavailable or the model revision differs, and give the reason. Report server reachability separately.

When the command can't refresh the local index, label the grep fallback and give its cause. Scan the same files with the same filters for literal terms. Order pages by number of distinct terms matched, highest first, then by path. Assembly keeps its binding and linked items first and adds up to five new pages in that order, subject to the caller's limits. The new `af kb grep` command scans without an index and gives path, line, and match for a literal term or pattern.

## Saved answer

**Proposed.** The manifest stores the ordered answer and its excerpts, where each item came from, omissions and their reasons, the base commit, changed files' blob IDs, and the versions of `af` and the text engine. Record deletions and any fallback. Test that local text search at the same commit, with the same task text, starting points, limits and versions, gives the same answer. For searches of uncommitted changes, save the answer alone.

`af` saves the local index and answer in the user's private cache. After 14 days it deletes answers that contain uncommitted text. It sends those answers neither to the server nor to shared logs. Mark found passages as quoted source material in both the displayed answer and the manifest. Briefs must treat them as data, with no instruction authority.

After approval, document search behavior in the architecture, command reference, and knowledge management process.

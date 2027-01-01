---
type: RFC Page
title: Retrieval and context assembly
description: Describes context assembly and field queries today, then the merge of graph, text, and semantic results, graph forms, manifests, replay, and the links between pages and code.
x-afakt-id: 01mb75esf4fs5ss2ah923mrs67
generated:
  by: antigravity/gemini-4-neon
  at: "2026-12-31T23:15:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T23:15:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      effort: high
      at: "2027-01-01T00:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [knowledge-base, search, agents]
sidebar: {label: Retrieval, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Retrieval and context assembly

## How `af kb` works today

Reading the code in `internal/app/kb/`, `internal/domain/`, and `internal/modules/knowledge/` shows two read paths on `main`:

- **`af kb assemble`** takes `--file` paths, `--id` permanent identifiers, and `--at COMMIT` (default `HEAD`). It loads the knowledge base strictly from that Git commit, never from uncommitted edits on disk. For each starting point, it matches `x-afakt-paths`, `x-afakt-code`, `x-afakt-id`, or exact page path. From those seeds, it walks `describes` and `superseded-by` forward until no new pages appear. Any non-retired, non-deprecated `Requirement`, `Constraint`, `Security Control`, or `Rules` record reached along that path enters `binding` as `K1`, `K2`, and so on, with quoted fields. Every starting match and binding item then adds its direct neighbors (one relation hop in either direction) into `index`. Each item records `step` (`from`, `by`, `back`), and missing coverage or broken relation targets enter `gaps`.
- **`af kb query`** reads files directly from disk (or `--root` without Git) and matches `NAME:VALUE` filters over front matter fields, tags, folders, `x-afakt-paths`, `x-afakt-code`, relations, nested `field.KEY` values, and `without:KEY`. It sorts matching files by path and never searches document body text.

Both commands skip prose, headings, and source symbols, and both reload and parse the repository on every invocation.

The answer of `af kb assemble` is a flat list in which each item records one step that led to it. A whole path never shows, and neither do the links among the items.

## Proposed retrieval pipeline

Context assembly remains a mechanical program that runs before briefs and plans. `af` runs it in a worktree, and a planned workflow activity on the server runs it centrally. This section is a **proposal**.

Where can a result come from? It has one of three origins, namely the graph, text search, or semantic search, and the graph doesn't share a ranking with the other two.

### 1. What binds comes from the graph

Binding items come from the records and files that the task names, along links with a type. An answer returns each one, and search never competes with them. That keeps every binding item (`K1..Kn`) and direct neighbor that today's walk finds.

The first version walks no further than today. A replay of 71 merged pull requests counted 189 pages that reviewing agents had cited and `af kb assemble` left out. A longer walk together with search found 43 of them, against 40 without the longer walk. Noise alone can explain a difference that small.

The report of the [first agent trial](evals.md#agent-trials) also advises walking further along links, for example to the pages below a folder, but this RFC doesn't take that over, because in the replay, even with no limit on the list's length, folders brought 12 of the 189 pages and 10 results of plain text search brought 40.

### 2. Text and semantic results compete for the places left

After the walk, assembly searches the local index with terms from the task: changed paths and symbol names. It also uses the titles of the starting records and any query text. It adds up to 10 results that the list doesn't have yet. A flag changes that number.

In the replay, 10 plain text results added to today's list recovered 40 of the 189 missed pages. Text search alone, without today's list, found 39 of them in its top 10. The 40 came at a cost of 710 added pages across the 71 changes, and no brief and no review of the pull request named 629 of them. That ratio keeps the limit near 10, and the [evaluation harness](evals.md) gives extra weight to precision.

Such a page isn't always useless. In another variant of the replay, with 20 added pages, an agent read 20 of the pages that no brief or review had named. It judged that 2 of them did bind the change and 4 were borderline. The agent knew what it judged.

### 3. The graph can help rank those places

The graph can also help decide which found pages get the places. The harness compares these ways of doing that.

| Way | What happens | What could go wrong |
| --- | --- | --- |
| Third ranked list | Pages near what binds form a ranked list that merges with the text and semantic lists | Pages with a lot of incoming links push the rest off the list |
| Boost | A page that search found moves up if a link joins it to what binds | It can't add a page that search missed |
| One more step | The best search hits become new starting points for one step along links | It adds pages, and a wrong hit brings its neighbors along |

The first version uses none of them. If somebody has to pick one before the comparison, take the boost, because it only reorders what search found.

### 4. Order, labels, and limits

An answer lists the three origins in a fixed order:

1. **What binds**, with its number (`K1`) and the link that led there.
2. **Linked**, the other items of the walk, as today.
3. **Found**, ranked, each labeled `text`, `semantic` or both. A result that the graph moved up or brought in also names the binding item that it links to.

Every item states how assembly found it:

| Source | Fields of the record |
| --- | --- |
| Walk along links | `from`, `by` (field or relation name), and `back` (the same `step` structure as today) |
| Text search | `method: "bm25"`, rank, normalized score, and matched headings |
| Semantic search | `method: "vector"`, rank, cosine score, model name, and matched headings |
| Both | `method: "hybrid"`, final rank, the rank from each, and the name of the merge rule |

Links in the body of a page are only weak hints for ranking, such as a tiebreaker. They never replace `x-afakt-relations` as formal edges of the graph.

An answer has a size limit. When it runs out of room, the lowest search results go first, and then linked items. A binding item never drops out in silence: if its quoted text doesn't fit, its ID and title stay in the list with a note. The answer ends by naming everything that it left out, and why.

### 5. Merging text and semantic results (open)

Text search runs locally over SQLite FTS5 with Best Matching 25 (BM25) ranking, with field weights (title and description above headings above body text). It works alone when no embeddings exist.

When sections and the query have vectors from the active model, semantic search compares the query's with every section's and gives each page the score of its best section.

**How to merge the two lists remains open.** In an earlier embedding trial, semantic search alone with a model of 4 billion parameters scored higher than a reciprocal rank fusion with text search, by 0.063 in normalized discounted cumulative gain at 10 (nDCG@10, 95% confidence interval 0.021 to 0.109). That trial judged only the pages that embedding models had returned, so a page that only text search found could count as wrong. With a smaller model, merging helped slightly on one of two sets of queries. For that reason, the merge step goes behind an interface with versions, and the harness compares these over judgments pooled from every method:

- Reciprocal rank fusion with a tunable constant `k` and a weight for each list.
- A weighted sum of scores, scaled for each query.
- Semantic order first, with BM25 rescuing exact identifiers, error codes, and paths.

### 6. Fallback with `af kb grep`

An earlier ruling requires a command `af kb grep`, which runs `ripgrep` over the repository when the index is missing, stale, or turned off. `main` doesn't have the command yet. In an earlier trial of text search, a ranked grep scored 0.95 nDCG on exact rare terms and 0.97 on lines of front matter, but only 0.20 to 0.29 on questions in plain language, because it ignores how rare a word is and doesn't reduce words to their stems.

## Showing the graph to the agent

Finding single items through the graph is one thing. Showing the agent how they connect is another, and no trial has tested whether that helps. In the first agent trial, 30 of 77 misses came from an agent that stood on a page with a link to the right one and didn't follow it. That's a reason to test the form. [One study](research.md#locagent) of finding code to change measured a small gain from a tool that walks a graph, and gaps between forms on fewer than 40 cases. It didn't measure finished work.

**Proposed comparison.** Give A to D the same pages, and change only the form:

| Setup | Form |
| --- | --- |
| A | A flat list without links |
| B | Today's form, one step for each item |
| C | A tree with the type and direction of each link, and with full IDs |
| D | B, and a command with which the agent walks the graph when it wants to |

D changes which pages the agent reads. Report it apart from A to C.

An example of C, with invented records. An arrow points the way that somebody wrote the link: `→` from the line above to this one, and `←` from this line to the one above.

```text
internal/retry/retry.go   (named by the task)
└─ ← x-afakt-paths  01mb799nmnf8pb39j26dh6f1k3  Architecture "Retries"
   ├─ describes →   01mb799mq4eexs479wx321nfbp  Requirement "Give up"      [K1]
   │  ├─ derived-from → 01mb799mczfenvcw42fzcx5raw  Need "Keeps running"
   │  └─ ← verifies    internal/retry/retry_test.go TestGivesUp
   └─ describes →   01mb799n5dfaran3npv9wr9wd3  Requirement "Say why"      [K2]
      └─ ← verifies    GAP: no tagged test
```

The runs should test an expectation. The tree probably helps most in review, where an agent follows a requirement on to its page and from there to code and tests. In simple lookups it probably helps least. The [evaluation harness](evals.md#comparing-how-answers-show-the-graph) measures it.

## Replay and manifest

An earlier context-assembly design, which this RFC keeps to, makes assembly a pure function of its inputs: the same inputs give the same manifest, byte for byte. Vectors arrive late, the model can be unreachable, and asking it again needn't give the same numbers. For that reason vectors are inputs too, and a repeated run doesn't call the model. Where the earlier design also takes the moment that an answer stands for, here the commit, the list of paths with their blob IDs, and `main`'s indexed commit take that place, because Git pins what the pages said, and no clock has to (**proposed**).

Every `af kb assemble` run emits a manifest. It holds the exact ordered `binding`, `index`, `search`, `gaps` and left-out lists with where each item came from, and the form that showed them. It also records each input, or its digest (**proposed**):

| Input | The manifest holds | Kept beside it |
| --- | --- | --- |
| Program | The assembler's build, the versions of schema, plan, indexer and merge rule, and the database engine and version | Nothing |
| Request | Starting paths and IDs, query text, limits, and the form of the graph | Nothing |
| Files | The commit (`HEAD` or `--at`), each path that differs from it with its blob ID or a mark that it's gone, and a digest of the whole list of paths and blob IDs | The content of uncommitted files |
| `main` | The indexed commit, or without one from the server the commit that the local clone last fetched, and the merge base | Nothing, because Git can fetch both |
| Model | `model`, `revision`, `dimensions`, `query_prefix`, `passage_prefix`, `chunking_version` | Nothing |
| Vectors | The coverage state with its reason, the hashes of sections that had no vector, and digests of the query's vector and of the section vectors used | The query's vector. Section vectors stay in the local cache |
| State of the run | Whether the server and the model answered, and each other freshness mark that the answer prints: `offline`, `embedding.status` (`complete`, `lagging` or `unavailable`) with its count `pendingSections`, and whether the answer's `main` commit is the indexed one or the local clone's | Nothing |

The coverage state is `complete` (every section had a vector), `lagging` (some had none), or `unavailable` (the run didn't use a vector, because of `offline`, `model_mismatch`, or `service_unreachable`). Vectors of another model, revision, dimension count, prefix set or chunking version count as `model_mismatch`. Retrieval ignores them, with a warning in the answer, and uses text search. A re-ranker's scores would be inputs like vectors.

**Exact replay** reads only the saved manifest. A **repeated run**, `af kb assemble --replay MANIFEST` (**proposed**), takes its inputs from that manifest. A section that had no vector stays without one, even if a vector has arrived since, and `unavailable` uses none at all. That way all three states give the same manifest. It takes the state of the run from the manifest too, and never asks the server or the model about it. Ties break by `x-afakt-id`, then path. A different result from the same inputs is a fault in the assembler, and the command says so.

**Inputs can disappear.** Cleanup deletes old vectors, a new indexer version deletes old fragments and can't remake them, uncommitted text expires, Git can drop a rebased commit, and the assembler itself changes. A second embedding of a section can give other numbers, which the digest shows. Then the command names that input and refuses, and never returns a manifest that looks like the old one. Exact replay still works for as long as somebody keeps the manifest. The earlier design has the same limit for records whose source has expired.

**Where inputs stay (proposed).** `af` writes them to the user's cache folder, readable only by that user, because uncommitted text can be private. It doesn't send them to the server for keeping. After 14 days it deletes the uncommitted text and query vectors, plus the section vectors that nothing has read. The manifest can quote that text and then needs the same care. The caller keeps it as long as the record of its run. `af` also reuses a query's vector for the same text and model. A run on the server reads committed text only, and keeps the manifest and the query's vector with the run.

## Maintaining relations

Search covers semantic and missing-link gaps, but clean front matter relations remain the foundation for binding rules and requirements.

The operator **decided** each check in this table. Its second column says what `main` has.

| Decided check | On `main` |
| --- | --- |
| `af kb check` looks at the whole repository, in pull requests, in the merge queue, and on `main`. The change that moves or deletes a file corrects the pages that point to it, so nothing stale reaches `main`. | Yes, for the files and folders that front matter names, through `//docs:kb_check_test` |
| `af pr check` also runs it when a branch deletes or renames any file, not only when it changes a page. | No. It runs it for a change under `docs/src/content/docs` or `docs/cue` |
| A function or type that a page names in `x-afakt-code`, and that its file doesn't have anymore, is a finding too. | Only for `Security Control` records, through `//docs:security_test`, and not in `af kb check` |
| On a `wip` or retired page, a link to code that's gone is advice. On a `draft` or approved page it's an error. `draft` means finished, but not approved. | No. A missing file or folder is an error on every page, whatever its status |
| A page without any link to code doesn't get an error. | Yes, except for `Security Control` and `Fault` records, whose schemas require `x-afakt-code` |
| Before each push, a quick version of the check runs offline and without Bazel, and refuses a push that leaves a page pointing at code that's gone. | No |
| The diff alone raises a warning for a path that a page mentions in its text and that the change removes. It raises one for a new folder of code that no page names, too. | No |

`af kb check` already fails on a relation to a page that isn't there, and that doesn't change. The operator also **decided** that pages that a reviewer used and the brief didn't have become suggestions for links. This RFC **proposes** how they arrive: an advisory pass such as `af kb links`. It has one more hint too.

- **Suggested missing relations (advisory report).** Lists those pages from reviews. It also compares Markdown body links, co-edited files in recent pull requests, and high-similarity search pairs against `x-afakt-relations` and `x-afakt-paths`, emitting concrete suggestions for a person or agent to review. It never edits files automatically.
- **Outdated relations (reviewer hint, non-blocking).** Flags pages whose linked code changed heavily since the page's last edit, reporting them to reviewers without failing CI checks.

## Links that no relation can say

The [first step of building](index.md#proposed-order-of-building), better links in the pages, has begun, because the operator asked for it. It showed that the answer still lacked 107 of the missed pages outside the rule files. One change gave 32 of them a link. Another 28 had other reasons. The remaining 47 stayed without one, because `docs/cue/relations.cue` has no relation that fits the two types of page:

| From and to | Pages |
| --- | --- |
| `Architecture` page to another | 16 |
| `RFC Page` to an `Architecture` page | 7 |
| 19 more pairs of types | 24 |

Links also have a cost. On five merged changes, the new links alone raised what binds from 1 to 3 entries to 8 to 24, and added 5 to 14 KB to a brief.

**Open, for the operator to settle.** How does a link between two architecture pages get into an answer? Such links are common in the text. On `main`, 217 of the 218 `Architecture` pages link to another one. Half of them link to at least 7.

| Way | Cost to the writer of a page | Cost to the reader of an answer |
| --- | --- | --- |
| A relation, `depends-on`, from one `Architecture` page to another | Judges which links are real needs, and writes a line for each | More linked items, each with its reason |
| `af kb assemble` follows a link in the text one step, and lists the page as linked, never as binding | None | Pages that the text only mentions arrive too, and nothing tells them apart |
| Neither, and text search finds these pages | None | No link shows. A page has to share words with the task and win one of about 10 places |

**Recommendation (proposed).** Let `depends-on` go from one `Architecture` page to another. It would mean that the design on one page relies on what the other decides. Requirements and RFCs have this relation already, and the site shows it as *needs* and *Needed by*. Only `Rules` have `see-also`, which reads *is related to* and wouldn't say why to open the page.

[Command execution](../../engineering/architecture/workloads/command-execution.md) needs [Launchers](../../engineering/architecture/workloads/launchers.md#exclusive-use), because `exec` fails while a launcher uses the workload alone. But [Artifacts](../../engineering/architecture/artifacts/model.md) points to [the page on agent tasks](../../engineering/architecture/agents/tasks-and-conversations.md) only to say that they're separate records, which is a weaker case for a relation.

This fits the earlier ruling. A writer records the link in `x-afakt-relations`, on one side only, and links in the text remain weak hints. The second way goes against that. Today's walk already lists the neighbors of a starting page in both directions, whatever the relation. With the new relation, these pages would show as linked without a change to that walk. They wouldn't bind or bring requirements with them. If two pages need each other, one of them records it, because the walk follows it both ways.

**A short answer (proposed).** The walk takes one step from a starting page. Linked items come in this order:

1. What today's relations and fields bring.
2. Pages that a starting page needs. One author chose them.
3. Pages that need a starting page, at most 10, because a central page can have dozens.

Within the second and third groups, a page that more starting pages link to comes first, then the order of `x-afakt-id`. When the answer runs out of room, items drop from the end of this list, after the search results. As [above](#4-order-labels-and-limits), the answer lists what it left out.

Building any of this waits for the operator's ruling.

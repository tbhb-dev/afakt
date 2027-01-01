---
type: RFC Page
title: Code indexing and graph
description: Proposes per-file code fragments with symbols and unresolved references, joined locally into a code graph, along with trial accuracy and open parser choices.
x-afakt-id: 01mb75etppfy7v4cfdga12ymez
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
tags: [knowledge-base, search, code-graph]
sidebar: {label: Code, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Code indexing and graph

## Scope and gate

**Decided.** The code indexing layer belongs to afakt on top of tree-sitter or a similar parser. No third-party product for code graphs becomes a dependency.

**Proposed gate.** Building the code graph waits until the [evaluation harness](evals.md) proves that knowledge base search helps agents and shows where code-graph edges add further value. Knowledge base text and semantic search come first. Code symbol indexing and cross-file linking follow only once agent runs justify the added parser and maintenance cost. [Test tags](tracing.md#tags-in-tests) are an exception, because reading their comment lines doesn't depend on a code graph.

## Fragments for source files

Source files follow the same fragment protocol as knowledge base pages. Each file produces one fragment keyed by `(repository_id, blob_id, parse_kind, indexer_version)`, with no path stored inside.

Each code fragment extracts:

- **Declared symbols:** functions, methods (with receiver type name), types, structs, interfaces, constants, and exported variables, along with their signature text, line range, and visibility.
- **Documentation comments:** leading doc comments attached to each symbol and package or module header comments, split into embeddable sections keyed by `section_hash`.
- **Unresolved references:** imported package or module paths, called identifier or selector names (`pkg.Func`, `recv.Method`), embedded types, and test function references, recorded as syntax-level names without guessing target paths.

### Why links remain unresolved until join

In a trial of a third-party code graph over this repository's Go code:

| Measured property | Trial result |
| --- | --- |
| Go caller-to-called-function pair recall | 96.6% |
| Go caller-to-called-function claim precision | 99.3% |
| False links among interface implementers | About 25% (one quarter) |
| Call links resolvable from one file alone | 0% (none) |

One file alone didn't hold enough context to compute a call link, and about a quarter of the tool's links between interfaces and implementers were false. Because of the first result, indexing splits between a stage for each file and a join:

1. **Fragment stage (pure, per-file, cacheable).** The parser extracts symbols, doc comments, and raw unresolved call and import references from one file's bytes, read as its parse kind says.
2. **Join stage (local or central, cross-file).** Once all active paths in a commit or worktree resolve, the linker joins imports and package or module namespaces against declared symbols to construct call edges and test links.

Because the join runs over the paths on the worktree's file list, editing or renaming a Go file updates its callers and called functions right away without re-parsing untouched files.

## From a requirement down to functions

[Tracing requirements](tracing.md) describes the chain from a requirement to its pages, code, and tests. A code graph would lengthen the chain at its lower end, below a folder that a page lists or a test with a tag. There it would add functions and the calls between them. An agent that changes a helper function could then follow the calls up to a listed file, and from there to the requirements. In the replay of merged pull requests, `af kb assemble` missed 52 of the 189 pages because no page listed the changed code. No trial has tested how much of that gap this path would close.

An edge from an interface to an implementer has an `inferred` label unless a full type checker resolved it, and never makes anything bind.

## Open choices

### 1. Running tree-sitter without cgo in `af`

`af` builds as a pure-Go binary (`CGO_ENABLED=0`) across Linux, macOS, and Windows. Standard tree-sitter bindings use cgo.

| Option | Strengths | Drawbacks |
| --- | --- | --- |
| **WebAssembly inside `af` (recommended)** using a pure-Go runtime with compiled grammar modules | Keeps `af` one static binary on Linux, macOS, and Windows. Sandboxes parser crashes and memory inside linear memory without inter-process communication or subprocess spawn cost | Larger binary size (about 2 to 5 MiB per bundled grammar). Slower than native C per file, requiring a cold-start and parse-speed benchmark |
| **Separate native parser helper binary** invoked by `af` over standard input and output | Native C parse speed and a smaller `af` binary | Doubles release packaging, code signing, notarization, and Windows or macOS distribution work, and adds process lifecycle and framing code |

**Recommendation.** Run tree-sitter grammars inside `af` through a pure-Go WebAssembly runtime, loading only the grammars needed for languages in the repository. Verify parse latency on a 5,000-file repository before committing to the runtime. Revisit a helper binary only if WebAssembly parsing exceeds the interactive edit budget.

### 2. Parsing Go files: `go/parser` and `go/types` against syntax-only parsing

Go is afakt's primary language, and Go's standard library provides both syntax parsing (`go/parser`, `go/ast`) and full type checking (`go/types`).

| Option | Strengths | Drawbacks |
| --- | --- | --- |
| **Syntax-only per file (`go/parser` for Go, tree-sitter for other languages) (recommended first)** | Pure Go with no cgo and fast parsing (about 1 ms per file, an estimate). Keeps fragments pure per file for worktree caching, and works even when the worktree doesn't compile yet | Can't resolve runtime interface implementations with 100% precision. Method calls on inferred variable types rely on name and package heuristics |
| **Full type checking (`go/types` and `go/packages`)** | Exact method dispatch and exact interface-implementer edges, eliminating the ~25% false implementer rate | Much slower and requires loading the whole Go module and generated Bazel or API files. Fails when uncommitted edits have syntax or type errors and breaks pure per-file fragments |

**Recommendation.** Use Go's standard `go/parser` for Go fragments without WebAssembly overhead or cgo, and tree-sitter for TypeScript, Starlight Markdown with JSX, Python, and shell files. Join call edges across files in the local index. Reserve optional `go/types` enrichment on `afakt-kb` (for clean `main` commits only) if the evaluation harness later demonstrates that interface-implementer accuracy moves review or planning outcomes.

### 3. Multi-repository queries

Today, every fragment belongs to one repository (decided), and `af` operates inside one checkout. Whether one search query may span two or more repositories (for example, searching shared rule schemas or companion repositories alongside the current checkout) remains open.

**Recommendation.** Keep the first build single-repository. Design the query request schema to take a list of `repositoryIDs` (initially constrained to length 1) so multi-repository search can join later without breaking the query interface or weakening per-repository authorization checks.

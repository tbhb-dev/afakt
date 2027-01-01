---
type: RFC Page
title: Tracing requirements
description: Proposes how `af kb` follows a requirement to its origin, pages, code and tests, how tests declare what they check, and what `af kb` can claim before the server stores results.
x-afakt-id: 01mb799k8tf1gby5bf5ht7r6tf
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T00:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      effort: high
      at: "2027-01-01T00:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [knowledge-base, search, requirements]
sidebar: {label: Tracing, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tracing requirements

A requirement leads back to its origin, and onward to pages, code, and tests. Tracing is a case of its own, because a missing step is the most useful part of the answer.

The operator **decided** that this RFC proposes tags in tests now, and that only stored results wait for the server. The rest of this page is a **proposal**.

## Where it stands on `main`

- Each [requirement record](../../processes/requirements-management/manage-requirements.md) has its origin in `derived-from`, such as a need, a constraint, or a threat. Its `x-afakt-verification` lists the checks that would prove it. A check has a name and a method, plus a sentence on what somebody sees.
- Architecture pages list the requirements that they describe, in `describes`. Their `x-afakt-paths` lead on to folders and files.
- No test says that it checks a requirement. A source comment or a test of the docs site sometimes names a requirement's file, as a pointer or as sample data, and nothing checks those.
- For a model or a proof, the procedure already says to put the requirement's ID and the check's name in a comment above the property that shows it.

That means that a recorded link never leads from a requirement to its tests, and the step to code goes only through the pages that describe it.

The planned [work management](../../engineering/architecture/work-management/requirements.md#verifications) already expects each test that refers to a requirement to give a verification, for the requirement's current text. Tags are the reference that it needs.

## Recorded links decide

A trace follows only links that somebody recorded: relations, paths of pages, and tags. Search and models may suggest a missing link. Somebody confirms each one in a reviewed change before it counts.

The main reason is precision. In [one study](research.md#recovering-links-from-requirements-to-code), models that read whole repositories recovered a lot of the links from requirements to code, and most of the links that they claimed were wrong.

## Four questions

Today, `af kb assemble` lists what a file or an ID links to, one step for each item. It doesn't show a whole chain, mark a gap, or reach a test, so a person or an agent still searches the tests for words that might match a requirement's sentence. The proposed command `af kb trace` answers each question from recorded links only.

1. **What does a requirement rest on, and what proves it?** Its chain, shown in the example below, which runs from its origin through the pages and the code to each check and to any test with a tag for that check.
2. **Which requirements does a change affect?** The answer starts at the changed files. It takes requirements that the change edits, then those that a page about the files describes, and those in a tag there. A changed file that leads to none shows as a gap.
3. **Where's a test missing?** Requirements with a check of method `test` that has no tag. A requirement that lacks such a check, or any check, shows apart, because an inspection or an analysis doesn't depend on a test.
4. **What needs somebody to look again?** Tags whose requirement changed its text after somebody confirmed them.

## The form of an answer

The answer is a chain from the requirement outward, and a step without a link appears as a gap. This example has invented records:

```text
Requirement 01mb799mq4eexs479wx321nfbp "Give up"
  comes from    Need 01mb799mczfenvcw42fzcx5raw "Keeps running"
  described by  Architecture 01mb799nmnf8pb39j26dh6f1k3 "Retries"
  code          internal/retry/  (listed by the page)
  check gives-up (test)
    tagged      internal/retry/retry_test.go TestGivesUp   text unchanged
  check after-restart (test)
    tagged      GAP: no tagged test
  check limit-shown (inspection)
    recorded    GAP: no link

Tags show what a test means to check. They aren't results.
```

## Tags in tests

### Go: a comment or an attribute

An earlier trial in Go tried two ways. One is a comment above the test, which any program can read from the file. With the other, a call to `t.Attr`, the running test reports the requirement's ID as part of its own output, so nothing has to match names afterward.

| | Comment above the test | `t.Attr` call in the test |
| --- | --- | --- |
| Read without running the test | Yes | No, it only shows up in a run |
| Languages | Every language with line comments | Go |
| Rows of a table-driven test | No natural place for each row | A call inside each row's run can name it |
| Tie to a result | Needs the test's name, read from the code | Arrives with the result in the output of `go test -json` |

**Recommendation.** The comment is the tag, in Go too, so there's one form everywhere. The trial didn't try a real Bazel run, table-driven tests, TypeScript, or Python, which leaves those open. Whether stored results later need `t.Attr` for table rows is a question for another trial.

### One form for each language

A tag is one line comment. It goes directly above the test that it describes, or at the top of the file when a script forms one test from start to end. All the languages share its words:

```text
afakt:verifies <requirement ID> <check name> <text digest>
```

For Go, that makes a directive comment, which Go's formatter leaves alone and documentation hides:

```go
//afakt:verifies 01mb799mq4eexs479wx321nfbp gives-up 3f9a1c2e
func TestGivesUp(t *testing.T) {
```

Every other language with tests in this repository puts the same words after its comment mark: `//` in TypeScript and JavaScript, and `#` in Python, shell and the script files of end-to-end tests.

```ts
// afakt:verifies 01mb799mq4eexs479wx321nfbp gives-up 3f9a1c2e
test("gives up after the limit", async () => {
```

It uses the permanent ID, which stays when a requirement moves to another part. A test with two checks has two lines. Because the scanner reads lines, a file with CRLF line endings reads the same on Windows as on Linux and macOS.

Its last word, the text digest, is a short hash of the requirement's sentence and of that one check, computed from their values and not from the file's bytes. `af kb trace` prints the whole line to copy. When either text changes, the digest no longer matches, and the check counts as unconfirmed until somebody reads the test and updates the line. The procedure already says that tests for the old sentence may not show the new one. The other option is to compare dates in Git's history, without anything extra in the tag. But then an unrelated edit of the line would confirm it, and nobody could confirm a test without changing it.

### What fails

A check fails when a tag points to a requirement or a check that doesn't exist, or to a retired requirement. It also fails on a line that doesn't parse. A stale digest only shows in the answer. Building any of this starts only after approval of the RFC.

### Tests that exist already

**Recommendation.** Add tags with the changes that edit the tests anyway. A tag is a claim that somebody has to check, and a change brings the person or agent who can check it. Tagging everything in one go would mean that a model proposes links across the whole suite, then somebody confirms each one without that context.

This has a cost. For a long time, a check with no tagged test may well have a test that nobody has tagged yet. The answer says `no tagged test` for that reason, and never claims that no test exists.

## What waits for the server

Keeping the results of test runs with their commit, and showing whether a requirement has passing evidence, wait for the server.

| Before that, `af kb` can say | It can't say |
| --- | --- |
| A test has a tag for this check | Whether the test ran, passed, or skipped |
| The tag points to a requirement and a check that exist | The test checks what the sentence says |
| Nobody changed the text since somebody confirmed the tag | The check holds on each operating system |

A skipped test isn't evidence. Even a tagged test that passes doesn't claim that afakt meets the whole requirement.

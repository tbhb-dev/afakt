---
type: RFC Page
title: Tags and checks
description: Defines the test comment, what each hash covers, and which platforms have current links.
x-afakt-id: 01mb99svrmeqrv3cbkn7my43nq
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T18:52:39Z"
tags: [requirements, testing]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tags and checks

**Proposed** throughout this page.

## One comment per pair

```text
//afakt:verifies <requirement ID> <check name> <requirement hash> <test hash>
```

In Go, put the tag directly above the test declaration, with adjacent lines for other pairs. Use the permanent requirement ID and a check from `x-afakt-verification` with method `test`. Report malformed, misplaced, or duplicate tags. Each hash is the first 16 lowercase hexadecimal digits of a SHA-256 digest. A random change has a 1 in 2⁶⁴ chance of matching the previous prefix.

On `main`, the longest requirement ID has 26 characters and the longest check name, `private-image-without-server`, has 28. With four spaces and the 16-character Go prefix, the longest line is 106 characters. Full hashes would give 202. The short form fits Go's 120-character limit. With a `#` and a space in Python, the same tag is 106 characters before indentation, above its 88-character limit. Keep Python out of the pilot and require a narrow line-length exception for its tag before adding it.

The spelling checker can flag parts of the ID and some hexadecimal words. Before adding the first Go tags, exempt only the ID and hash fields in well-formed tag lines and keep checking the check name. Leave the spelling dictionary for words.

## Bytes to hash

### Requirement

For the requirement, encode one compact UTF-8 JSON array, without a byte order mark, whitespace between values, or a final newline. Its fields in order are `where`, `while`, `when`, `if`, `system`, `shall`, then the selected check's name, method, level, platforms, and `shows`. Encode missing optional fields as JSON `null`, except a missing platform list means all three. Sort the platform strings by ascending UTF-8 byte order (`Linux`, `Windows`, `macOS` when all apply). Preserve the order of `while` entries.

Encode a quote as `\"` and a backslash as `\\`. Escape each control character from U+0000 through U+001F as `\u00xx` with lowercase hexadecimal digits. Write every other character as literal UTF-8, including slashes and characters above U+007F. Preserve the decoded strings without Unicode normalization. YAML layout, status, and other checks fall outside the hash.

### Test

Normalize CRLF to LF on every platform and preserve all other bytes. A tag line is a standalone line comment in the format above, with single spaces between fields and optional leading or trailing spaces or tabs. Remove each such line inside the test span, including its LF if present. In Go, hash from the `func` token of the top-level test in a `_test.go` file through its closing brace. This includes nested tests and inline tables. The span starts after the tags above the declaration.

Shared helpers, imports, skips in suite setup, and tables or fixtures outside the declaration can change behavior without changing the test hash. Report changes in known platform eligibility or location even if the hash matches. Measure during the pilot whether the hash misses changes that reviewers care about.

## Pair state and coverage

A pair is current when both hashes match a check on a live requirement. If either hash differs, the pair is unconfirmed. Confirm pairs independently. Under [Manage requirements](../../processes/requirements-management/manage-requirements.md#change-a-requirement), spelling corrections can leave the requirement approved. Because the check compares bytes regardless of meaning, a spelling fix to hashed text leaves pairs unconfirmed. It doesn't block the change on its own.

For each required platform, show whether a current pair can run there. Use file and target constraints, marking uncertain eligibility as unknown. A Linux-only test leaves a gap on macOS and Windows for a check that expects all three. A current pair can still skip at run time.

Makers confirm after reading both sides. Independent reviewers judge whether the test exercises the check for the submitted head. A change of meaning returns an approved requirement to draft so an independent reviewer can approve it again. The status comes from the record. Approval leaves the hashes as they were.

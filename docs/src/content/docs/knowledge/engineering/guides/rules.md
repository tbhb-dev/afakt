---
type: Guide
title: How to confirm rules
description: What the page of rule drafts shows, and how the maintainer confirms what's on it.
x-afakt-id: 01mapzqtp6er0aq2gjf1atnb98
x-afakt-guide-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T16:13:02Z"
---

# How to confirm rules

A change to a rule is in force as soon as it reaches `main`, before the maintainer reads it. [Rule drafts](/knowledge/engineering/rules/drafts/) shows each rule that's new, changed, or removed since the maintainer last confirmed the rules, with its old text, its new text, or both. The page does the same for a topic's own fields, such as its scope and exceptions. A last section lists the topics with the status `draft`.

The maintainer confirms, or a review by an agent that the maintainer asked for. What needs the maintainer's own opinion stays on the page until they give it.

## Confirm a rule

The file `docs/rules-confirmed.json` names the confirmed commit of `main`. `all` is for every rule, and `except` is for single rules or topics:

```json
{ "all": "<commit>", "except": { "go-009": "<commit>", "engineering/go": "<commit>" } }
```

A key with a slash is a topic, and stands for the topic's own fields, not for its rules.

The page gives the commit that it shows the rules of. Use that commit, and never a newer one, because a newer one would confirm changes that nobody read.

- To confirm one rule or one topic, set its entry in `except` to that commit, and leave the rest alone.
- To confirm everything on the page, set `all` to that commit. Keep the entries of `except` that are newer, and drop the others.
- To leave one rule on the page while you set `all`, give it an entry with the commit that it had before.

You can't confirm an entry that the page marks as not on `main` yet, because no commit of `main` has its text.

## See the page locally

The script needs the whole history and a current `origin/main`. It writes `docs/rule-changes.json`, which Git ignores. Then start the site:

```sh
git fetch origin main
node docs/rule-changes.mjs
bazelisk run //docs:dev
```

Without that file, the page says that it doesn't know which rules changed. Delete it before you run the tests of the built site, which expect a build without it.

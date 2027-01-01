---
type: Process
title: Workflow engine design
description: Starting points for people and agents who design the workflow engine and check its behavior.
x-afakt-id: 01mb6m2kjmefztgqgtdbsgw83r
x-afakt-process-status: wip
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T05:47:39Z"
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine design

Start with a question about a run. For example, if one check fails while another still runs, what should the caller see?

The [references](references.md) point to ways to describe the choices and test the result. Use [requirements management](../requirements-management/index.md) to record who needs the behavior and what evidence would show that the engine provides it.

## From a question to a check

In the [computational model](../../engineering/architecture/workflow-engine/computational-model.mdx), a caller gets the first successful result from two checks. The other check can still write a record. Use that example to separate four questions.

- **Design.** Could the caller continue while the other check can still write? Compare the alternatives and their consequences for the caller and the service.
- **Specification.** Which transitions does the language allow after the first success? Describe the configuration and what each observer can see.
- **Validation.** Can the person or agent who gets the reply remove the record? Try the task with them. Record whether a late write can undo their work.
- **[Verification](verification/index.md).** Does the engine keep the promise in the requirement? Identify the observation that would disprove it and the evidence a reviewer can check.

For example, a caller deletes a record after the reply. A late write puts it back. Even if the engine selected the right winner, the caller may need a stronger guarantee.

## Write an architecture page

Start with the concept. Use the terms in the [glossary](/knowledge/terms/) to define it and explain why it matters. Describe the rule, the state it affects, and the limits of the guarantee before introducing a scenario. Distinguish a decision from a proposal. Use headings that name the question or concept.

Pair each central rule with a worked example. Give the starting conditions, trace the relevant transitions, and explain what the result demonstrates. Use the `WorkedExample` component with a stable ID such as `example-repair-cycle` and a title such as **Example 1. A repair cycle**. Link to the ID so the browser opens the example even when the reader has collapsed it. Explain the result in prose so readers of the Markdown export can follow it too. Use a `.mdx` file when the example needs a component. See [Control flow](../../engineering/architecture/workflow-engine/control-flow.mdx) and [Abstract syntax](../../engineering/architecture/workflow-engine/abstract-syntax.mdx).

End the discussion with any open question and the consequence of each choice. Keep the [inventory](../../engineering/architecture/workflow-engine/open-questions.md) in sync.

Use this order for supporting material. Omit sections that have no entries.

1. **Related pages** links to internal pages. Explain what each page adds.
2. **References** comes from the citations in the page. Add external works to `docs/src/bibliography.json` in Citation Style Language JSON. Prefer a stable link to the original source. Write `[@rfc6901, sec. 6]` for a parenthetical citation with a locator, or `@rfc6901` to use the author as part of a sentence. Escape the at sign in a literal handle with `\@`. The site treats `@tbhb` in prose as the operator handle. The site formats citations and references in American Psychological Association (APA) style. Set `bibliography: false` in front matter to link citations to the [site bibliography](/knowledge/bibliography/) instead.
3. **Footnotes** clarify a detail that readers can skip without losing the argument. Use Markdown footnotes and put their definitions last. Keep the rule and its assumptions in the main text.

---
name: kb-write
description: Use when you add or change a term or a requirement, and when you edit an architecture page in afakt's knowledge base.
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Add or change knowledge

Use the [kb-context](../kb-context/SKILL.md) skill first, to find what binds the page that you're about to write.

Where a command starts with `af`, run `bazelisk run //cmd/af-next --` in place of that word.

## Look for an existing record

Search before you write, and change the record that covers the subject instead of adding a second one.

- For a term or a requirement, search the text: `grep -rni "some words" docs/src`.
- For an architecture page, ask by code: `af kb query type:Architecture code:internal/modules/secrets`.

## Follow the page for the kind

- For a term, follow [Manage terms](../../../docs/src/content/docs/knowledge/processes/knowledge-management/manage-terms.md).
- For a requirement, follow [Manage requirements](../../../docs/src/content/docs/knowledge/processes/requirements-management/manage-requirements.md).
- For an architecture page, read [afakt architecture](../../../docs/src/content/docs/knowledge/engineering/architecture/index.md) and the [schema](../../../docs/cue/architecture.cue), which says what each status means.
- For the front matter of any page, read the [frontmatter rule](../../../docs/src/rules/engineering/frontmatter.yaml) and its [guide](../../../docs/src/content/docs/knowledge/engineering/guides/frontmatter.md).

A page's folder says what it's about, and its front matter says what state it's in. Print the ID of a new page or record with `af kb generate-id`.

## Declare the relations

Put each link that has a meaning in `x-afakt-relations`, on one side only, as the [relations rule](../../../docs/src/rules/engineering/relations.yaml) says. A target is a relative path or a URL, always in a list. The [relations guide](../../../docs/src/content/docs/knowledge/engineering/guides/relations.md) has the names and their direction.

Name under `describes` each requirement that an architecture page links in its text. Otherwise `af kb assemble` leaves it out.

## Leave approval to another agent

Whoever changes a requirement's sentence sets its status to `draft`, as [Manage requirements](../../../docs/src/content/docs/knowledge/processes/requirements-management/manage-requirements.md#change-a-requirement) says, and never approves their own text.

## Check

Run `bazel test //docs:kb_check_test`, and then the other tests that the page for your kind names.

---
type: Architecture
title: Gaps in the model behind the project management workflows
description: What the workflows of project management still need from other designs.
x-afakt-id: 01mb12wmvjecban9zc6hj61wt6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Gaps in the model, order: 13}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Gaps in the model behind the project management workflows

This page says what the [workflows of project management](index.md) still need from other designs.

## Gaps in the model

The model of [integrations](../integrations.md) lacks some parts that the workflows need. Each one is a proposal:

| Gap | Proposal |
| --- | --- |
| Where does afakt keep what it still has to read? | In a list to read, one of [the service's own tables](../integration-service/intake.md#the-services-own-tables) |
| How does afakt read a [comment before its issue](read/index.md#moves)? | The comment's entry has a link to the entry of the issue, and isn't due before that one is over |
| [How far back](compare/requests.md#the-cursor) does a comparison look? | Each repository of an integration has a cursor |
| When did afakt last look for [deleted comments](compare/requests.md#deleted-comments)? | Each repository has the time when its last whole list of comments began |
| In which repository does afakt open the issue of a question or a work item? | The integration has a setting for each of the two kinds |
| Does a merged pull [need a change](read/storing.md#merges-of-configuration-files)? | A target's record says in which repository, branch, and folder its configuration files are. An attempt's record has the repository and the source branch of each of its pulls |
| Which text did a person [accept from a stranger](read/storing.md#strangers)? | The acceptance is for one version, and fails if that's no longer the newest |
| How does afakt recognize [an outside account](read/storing.md#edits-that-need-a-right)? | By the number that the forge gave it, because somebody else can take over an old name |
| What becomes of a change that the forge [doesn't take](write/index.md#moves)? | The entry is `Refused`, with the reason. A change to the record ends that, and so does a person who sends it again |
| Do the branch rules [require afakt's check](compare/requests.md#rules-of-the-target-branches)? | The repository's record has the answer, with the time |
| When did the forge [refuse the credentials](common-rules.md#who-calls-the-forge)? | The forge connection or the installation has the time, which the port writes |

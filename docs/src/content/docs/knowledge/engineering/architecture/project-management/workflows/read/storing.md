---
type: Architecture
title: Storing in the read workflow
description: What becomes of a record from the forge, of merged configuration files, and of edits that need a right.
x-afakt-id: 01mb12wmnrfq9vqwasgw5mkv9y
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Storing, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Storing in the read workflow

This page says what the [read workflow](index.md) does with a record from the forge.

## What becomes of a record

`StoreRecord` compares three versions: the one on the forge, afakt's own, and the last that both sides had in common.

| Situation | What afakt does |
| --- | --- |
| The forge's version is the last one that afakt has seen or sent | Nothing. That's how it recognizes its own changes |
| The forge has the last word, for example about a pull | afakt's record becomes the same as the forge's |
| afakt has the last word, as for a work item | The edit is a [request](#edits-that-need-a-right) |
| Both sides changed, and afakt has the last word | afakt's version stays, for the parts that both changed. The one outside gets it back through the list of changes to send |
| afakt doesn't know the record | It makes one that has a link and its [source](../../../work-management/index.md#parts-of-every-record). A [stranger's](#strangers) issue arrives as a request |
| The forge [no longer has the record](../../integrations.md#external-records) | The link says so. An open pull ends as `Closed`, and a work item or a question goes on without its issue |

**All that belongs together changes in one transaction.** A pull changes together with its head, and with the reviews and checks of that head. Workflows then never see a new verdict next to an old head. The [change events](../../../events/delivery.md#from-a-change-to-the-stream) commit there too.

**A pull in the merge queue needs a second look.** GitHub makes the [tested commit](../../../work-management/pulls.md#merges) after the pull has entered the queue. Until Read has seen it, the entry stays and is due again after 30 seconds. afakt has to report its check on that commit, so the merge can't happen without it.

## Merges of configuration files

A pull can contain [configuration files](../../../change-management/environments.md#configuration-files), which a program such as Argo CD applies after the merge. Such a merge alters a target, so afakt needs a change for it. Who writes that change depends on the pull:

| The merged pull | What `StoreRecord` does |
| --- | --- |
| Belongs to an attempt, as a step or as part of a way back | Records only the merge. The change is there already, and a second one would be about the same step |
| Doesn't belong to an attempt, whoever opened it | Records the merge, and writes an `open` change in the same transaction. Its only step is to apply that commit. The change also gets the pull's targets, its verdict, and the operator's yes, if the pull has them |
| Has no configuration files | Records the merge |

- **The attempt's record decides.** It has the repository and the source branch of each pull [before the forge gets the pull](../../../change-management/workflows/targets.md#pulls-with-configuration-files), and the branch's name contains the attempt's ID (proposed). Read compares both. That counts only for a pull by afakt's own account from the same repository, because others can copy a name.
- **An attempt that's over still has its pulls.** A late merge of one doesn't lead to a second change either.
- **The merge is the cause of the change.** Before Read writes one, it looks for a change with that cause. A second read, or one after a lost webhook, finds it.
- **Read doesn't judge or start anything.** The work service sees the open change and does what comes next. In safe mode, nothing starts before the end of it.

## Edits that need a right

**The account decides, by its number.** The integration says which person it belongs to. The work service checks in afakt what that person may do, as for an edit in the web UI.

| Edit on the forge | If the person may do that | Otherwise |
| --- | --- | --- |
| Another title or text for an issue | The item gets a new version | The issue gets the old text back |
| Closing an issue as finished | The item becomes `Done` if [its conditions](../../../work-management/work-items.md#conditions-for-done) hold. If not, the issue opens again, with a comment that says what's missing | The issue opens again |
| Closing an issue as not planned | afakt [drops the item](../../../work-management/work-items.md#parents-and-children) with that reason, unless it still has an open child, pull, or change. In that case, the issue opens again, with a comment that names them | The issue opens again |
| Opening an issue again | The item opens again too | The issue closes again |
| A comment on a question's issue | It becomes an answer, if [the right person](#approvals) wrote it | Only a comment, without an effect |
| A review of a pull | Its verdict counts | afakt shows the verdict and doesn't count it |

Read never writes to the forge. What has to go back is a new entry on the list of changes to send.

### Strangers

A stranger is an account that belongs to nobody in the project, and an issue from one becomes a [request](../../../request-management/handling.md#strangers). What the account writes comes in as text that [waits for a person](../../integrations.md#edits-from-outside), and no agent gets it before that. Until then, the stranger can still edit or close their issue, and afakt follows. After the acceptance, an edit by the stranger goes back, and they can still close their issue, which withdraws the request. The table above is about the issues of work items and questions. On the issue of a request, an edit by anybody but the stranger goes back. A close by a person with access declines the request, and a reopening opens it again.

**A person accepts the version that they saw** (proposed). Otherwise, somebody could put orders for an agent into a text right before the click. Does afakt know of a newer version by then? It refuses the acceptance, and shows the person the new text. An edit that afakt reads only afterward goes back, as after every other edit by a stranger to an accepted issue.

### Approvals

Nobody gets around an approval by editing on the forge:

- **A changed text is a new version.** The approval belongs to the old one, and the item goes [back to a review](../../../work-management/workflows/work-item/index.md#moves). That's the same for an edit in afakt.
- **A verdict is about one commit,** and never about a later head. For an approval, afakt also has to know which versions of the items and the plan [the reviewer saw](../../../work-management/reviews.md#verdicts).
- **When somebody dismisses a review on GitHub,** an approval stops counting. After `ChangesRequested`, the findings are still open, because only [a reviewer closes them](../../../work-management/reviews.md#verdicts) (proposed).
- **An answer needs the right author, and nobody else may have edited it.** On GitHub, others with write access can change a comment, and its [API says who did](https://docs.github.com/en/graphql/reference/interfaces). An edited answer counts only if each editor is the person that the question is for.
- **What comes from afakt's own account never counts as a person's.** Agents write under it.

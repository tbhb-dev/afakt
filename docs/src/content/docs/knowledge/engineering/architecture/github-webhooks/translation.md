---
type: Architecture
title: Translation of GitHub's events
description: Which of GitHub's events become an external event in afakt, what each one keeps, and what happens with the rest.
x-afakt-id: 01maykfptheaqr4xnqpccp7vrp
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:10:00Z"
tags: [afakt, events, github, architecture]
sidebar: {label: Translation, order: 1}
x-afakt-relations:
  describes:
    - "../../../../../../requirements/server/event-without-content.yaml"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Translation of GitHub's events

This page is for people and agents who build the receiver or read its events. It describes a proposal, of which the receiver translates only `pull_request` today. The [event format](../events/envelope.md) explains the fields.

**One webhook becomes one event, or none.** The type says which kind of record to read, and doesn't repeat GitHub's action. The reader does the same whether somebody closed a pull request or changed its title: it reads the pull request.

## Events that afakt uses

The [list of GitHub's events](https://docs.github.com/en/webhooks/webhook-events-and-payloads) explains the first column.

| GitHub's event | Kind in afakt | `id` | `parent` | `version` |
| --- | --- | --- | --- | --- |
| `pull_request`, every action | `pull` | Its number | | The newest commit |
| `push` to a branch | `branch` | The branch's name | | The newest commit. After a deletion, there's none |
| `pull_request_review` | `review` | The review's ID | The pull | The commit that the review is about |
| `check_run`, `check_suite`, `status` | `check` | The commit that it belongs to | | |
| `issue_comment`, for a comment on an issue or in the conversation of a pull request | `comment` | The comment's ID | The pull or the issue | |
| `pull_request_review_comment`, for a comment on a line of code | `review-comment` | The comment's ID | The pull | The commit that it's about |
| `issues` | `issue` | Its number | | |

Each event also has the repository's ID, and the time of the change if GitHub says it. An event from an organization's webhook doesn't say which installation it belongs to, so calls use the installation of the integration that has the repository. The build of a workspace image starts from a `branch` event (planned).

- **A merge has no kind of its own.** It arrives as a change of the pull request, and so does its way through a merge queue.
- **For a check, the reader reads all check runs, check suites, and statuses of the commit.** GitHub's API can [list the statuses of a commit](https://docs.github.com/en/rest/commits/statuses), but can't look one up by its ID.
- **A workflow that GitHub can't start doesn't have a check run.** That happens after a mistake in the workflow's file, for example. Only its [check suite](https://docs.github.com/en/rest/checks/suites) shows the failure, as `startup_failure`.
- **Comments on code have a kind of their own,** because GitHub's API has another address for them. In afakt, both can become the same kind of record.
- **A deleted comment or issue isn't special either.** The integration service doesn't find it at GitHub any more, and notes that.
- **afakt's own changes come back as webhooks.** The receiver passes them on like any other, and the integration service recognizes them.

## Events that afakt ignores

The receiver doesn't publish any other event. It answers with a success and doesn't count them yet. The name comes in a header without a signature. For that reason, a future count takes only the names on this page, and puts the rest under `other`.

| GitHub's event | Why afakt doesn't need it |
| --- | --- |
| `workflow_run`, `workflow_job` | The check runs and the check suite of the same commit say what afakt needs |
| `push` of a tag | afakt doesn't read tags yet |
| `ping` | GitHub sends it once, for a new webhook. The answer shows that the address and the secret are right |
| `installation`, `installation_repositories`, `repository` | The integration service finds a new, renamed, or deleted repository when it compares, and a suspended or removed installation at its next call. These can follow later if that's too slow |

**The operator selects only the used events in the webhook's settings,** so that GitHub doesn't send the others at all. Through an organization's webhook, GitHub sends [`check_run`](https://docs.github.com/en/webhooks/webhook-events-and-payloads#check_run) when a check run starts to exist and when it ends. It sends [`check_suite`](https://docs.github.com/en/webhooks/webhook-events-and-payloads#check_suite) for the end of a suite. Requests to run a check again don't come that way, and afakt doesn't need them.

## An example

GitHub reports a new commit in pull request 42. afakt publishes this to `afakt.external.github.1296269.pull`:

```json
{
  "specversion": "1.0",
  "id": "github:72d3162e-cc78-11e3-81ab-4c9367dc0958",
  "source": "https://github.com",
  "type": "dev.afakt.external.pull.changed",
  "time": "2026-01-15T09:30:01Z",
  "data": {
    "kind": "pull",
    "id": "42",
    "repositoryID": "1296269",
    "version": "6dcb09b5b57875f334f61aebed695e2e4193db5e",
    "changedAt": "2026-01-15T09:30:00Z"
  }
}
```

## Allowed values

| Value | Allowed |
| --- | --- |
| Numbers and IDs | Up to 20 digits |
| Commits | 40 or 64 lowercase hexadecimal digits |
| Branch names | Up to 255 bytes, without control characters |
| Times | A date and time in UTC |
| Delivery ID | Up to 64 letters, digits, and hyphens |

**If a value doesn't fit, the receiver publishes nothing.** It answers with an error and logs which field was wrong, but not its value. That can only happen if GitHub changes its format, or if afakt has a mistake.

**A branch name is the only text that a person can choose.** Whoever pushes a branch has write access, but that can be a tool that makes the name out of a stranger's text, such as the title of an issue. Names can also contain `$(…)` or invisible characters. A reader treats the name like any text from outside: it escapes the name wherever it shows it, and quotes it in a command. A message to an agent has afakt's ID for the branch instead, because a name can also contain an order.

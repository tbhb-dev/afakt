---
type: Architecture
title: Event format
description: The fields and names of afakt's events, the contents that they leave out, and the catalog with a record for each type.
x-afakt-id: 01mayjn6ptfawryxwnnywnsmsg
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T15:20:00Z"
tags: [afakt, events, architecture]
sidebar: {label: Format, order: 1}
x-afakt-relations:
  describes:
    - "../../../../../../requirements/server/event-without-content.yaml"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Event format

This page is for people and agents who send or read events. It describes a proposal. Of it, afakt sends only the external event for a pull request, which has [this schema](../../../../../../../../api/events/v1/external-pull-changed.json). The change events of projects go into the outbox, and afakt never sends them.

## An example

Somebody stopped a workload, and its record changed:

```json
{
  "specversion": "1.0",
  "id": "01981c5e-6d0a-7c3e-9a51-2f7f0c6f4b10",
  "source": "urn:afakt:server",
  "type": "dev.afakt.workload.changed",
  "time": "2026-01-15T09:30:00Z",
  "afaktproject": "project_01k0e5wv8afh7scmzk9hq26ts4",
  "data": {
    "kind": "workload",
    "id": "workload_01k0e5wv8afh7scmzk9hq26ts5",
    "revision": 7
  }
}
```

## The envelope

Each event is a JSON document of at most 8 KiB, in the form of [CloudEvents 1.0](https://github.com/cloudevents/spec/blob/fc1f6f31f5f011a72183f1bcea20c987cb683ade/cloudevents/spec.md). It's the whole body of the NATS message.

| Attribute | Value |
| --- | --- |
| `specversion` | `1.0` |
| `id` | For a change event, the ID of its outbox row. For an external event, the outside system's name and its own ID for the delivery, such as `github:` and the delivery ID |
| `source` | `urn:afakt:server`, or the address of the outside system, such as `https://github.com` |
| `type` | [One of three forms](#names) |
| `time` | The time of the change, or of the webhook's arrival, in UTC |
| `afaktproject` | The project of the record. A record without a project doesn't have it, and neither does an external event |
| `traceparent` | The [trace context](https://www.w3.org/TR/trace-context/) of whatever caused the event, if there is one. For a webhook, or a request from a workload, afakt starts its own, so that nobody outside can choose it |
| `data` | The fields below |

**The attributes keep the names from CloudEvents,** which allows only lowercase letters and digits. The fields in `data` have names in `camelCase`.

**afakt leaves out `subject`,** which is optional. It would only repeat the ID, and it's easy to mix up with the subjects of NATS.

## The data

A change event has three fields:

| Field | Value |
| --- | --- |
| `kind` | The kind of record, such as `workload` |
| `id` | The record's ID in the API |
| `revision` | The record's revision after the change. A reader that already has this one, or a newer one, ignores the event |

An external event has other fields, because the outside system has its own IDs and doesn't know afakt's revisions:

| Field | Value |
| --- | --- |
| `kind` | What to read there, in afakt's words, such as `pull` for a pull request |
| `id` | How to find it there, such as the number of the pull request |
| `parent` | The `kind` and `id` of the record that it belongs to, if a reader needs that to find it. GitHub finds a review only through its pull request |
| `repositoryID` | The repository's ID in the outside system, because its name can change |
| `installationID` | The installation of the GitHub App, if the webhook came through one. An event from an organization's webhook doesn't have it. Calls use the installation of the integration that has the repository |
| `version` | What the outside system said, such as the newest commit |
| `changedAt` | When it changed there, if the outside system says so. It shows how far behind afakt is |

**`version` is a hint, and never a fact.** After two quick pushes, GitHub shows only the newest commit, and the hint is how afakt learns about the one before.

## Contents that aren't allowed

- **The new state of the record.** Events can arrive in the wrong order. A reader that trusted their content could end up with an old state.
- **Secrets.** The streams have more readers than the secret store.
- **Text from outside,** such as the title of a pull request or a comment. It could contain instructions for an agent, and whoever reads the event would have to know that.

IDs and commits from outside are data from strangers too. The receiver accepts only the form that they should have, such as a number or a commit's hash.

**The name of a branch is the one exception,** because the outside system has no other ID for it. It can contain almost any text, so whoever shows it has to escape it.

## Names

| Event | Type | NATS subject |
| --- | --- | --- |
| Change | `dev.afakt.<kind>.changed` | `afakt.events.<project>.<kind>.<id>` |
| Change, for a record that's gone | `dev.afakt.<kind>.deleted` | The same |
| External | `dev.afakt.external.<kind>.changed` | `afakt.external.<system>.<repositoryID>.<kind>` |

- **The kind is the record's name in the API,** in the singular, such as `llm-profile`. An external event can have a kind that afakt's API doesn't have, if the reader needs that to find the record outside.
- **A record without a project has `_operator` in place of the project,** such as a worker.
- **`changed` also covers a new record.** Events can arrive in the wrong order, so a reader could get a change before the creation. It couldn't rely on a separate type.
- **`deleted` is separate,** because the reader can't read the record any more. It [only confirms](delivery.md#order-and-repeats) that it's gone. afakt never uses an ID twice, so nothing comes after it. The event has the record's last revision plus one.
- **A more specific name,** such as one for a launch that has ended, only comes with a reader that needs it.

## Changes to a type

**An event has no version number.** One pull request changes the schema together with the sender and all readers. No code in afakt handles the old form.

The stream can still have events in the old form right after an update. A reader doesn't try to understand such an event. It confirms and counts it. Then it reads its records again, as it would after a gap.

In hosted mode, servers with different versions can run side by side for a short time. The same rule covers that.

## The catalog

Each type has a YAML record in `docs/src/events/`, such as [this one](../../../../../../events/workload-changed.yaml). `docs/cue/event.cue` has the exact rules, and `//docs:records_test` checks them. A record has these fields:

| Field | Says |
| --- | --- |
| `title`, `description` | What happened |
| `x-afakt-event-type` | The type |
| `x-afakt-event-stream` | The stream. The [streams](delivery.md#streams) have their own limits, so a record doesn't repeat them |
| `x-afakt-event-sent-when` | What has to happen before afakt sends it |
| `x-afakt-event-schema` | The JSON Schema of the event, in `api/events/v1/`. It comes with the code that sends the event |
| `sent-by` | The one part of afakt that sends it |
| `read-by` | The parts of afakt that read it |

**A draft can be without a reader and a schema.** An approved record has both, because nobody should build an event that nobody reads.

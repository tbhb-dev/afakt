---
type: Architecture
title: Artifact storage
description: Where the files of artifacts are, the order of writes, what a crash leaves behind, how unused files go, backups, and a move to another store.
x-afakt-id: 01mb1byvtnerv8wb56y5df1vme
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-29T17:10:00Z"
tags: [afakt, artifacts, architecture]
sidebar: {order: 2}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/artifact-version-whole.yaml
    - ../../../../../../requirements/server/artifact-files-in-use.yaml
    - ../../../../../../constraints/s3-one-key-at-a-time.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Artifact storage

The files of artifacts are in one store, and everything else about artifacts is in the server's database. The store can be a folder or a service that speaks the protocol of Amazon Simple Storage Service (S3). This page is for people and agents who build it. The operator has decided on these two kinds, behind one interface, with the records in the database. Everything else is a proposal.

## One interface

The use cases don't know which store they have:

| Method | Does |
| --- | --- |
| `Put(name, size, reader)` | Writes a file. Returns once the store has confirmed the whole file. The same name again is fine, because it has the same content |
| `Get(name, offset, length)` | Reads a file, or a part of it. A browser needs that for a video |
| `Delete(name)` | Deletes it. Deleting a missing one succeeds |
| `List(prefix)` | Returns names, sizes, and times |
| `Status()` | Says whether the store works, and how much room is left if it knows |

The errors are `not-found`, `unavailable`, `denied`, and `full`. As for the [secret store](../secrets/stores.md#interface), one suite of tests runs against both, so that a use case never has to care which of them a server has.

| | Folder | S3 |
| --- | --- | --- |
| For | One server on one computer. It's the default, without any setting | A server that runs in a container, or two or more servers for one deployment |
| Where | `artifacts/` in the server's data folder | A bucket, with the settings `endpoint`, `region`, `bucket`, and `prefix` |
| Writes | To a temporary file in the same folder, which it then syncs and renames. After that, it syncs the folder | One request for each file. It can have [up to 5 GB](https://docs.aws.amazon.com/AmazonS3/latest/userguide/upload-objects.html), far above the [limit](model.md#limits) |
| Protection | Only the server's user can read the folder | The bucket is private. The server is the only one with a key |
| Credential | None | An access key, which is a [secret](../secrets/index.md) like any other. A workload never gets it |

**The files always go through the server.** A browser or a workload never gets an address of the bucket. afakt can then check each request, and both stores behave the same.

**From S3, the design needs little:** writing, reading a range, deleting, and listing. A read has to find what an earlier write has confirmed, which [Amazon promises](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Welcome.html#ConsistencyModel). Conditional writes aren't necessary, and other stores differ in them. The settings check at the start writes, reads, lists, and deletes a small file.

## Names in the store

A file's name is its content's SHA-256 digest, below the deployment and the project:

```text
PREFIX/DEPLOYMENT_ID/PROJECT_ID/DIGEST
```

- **The deployment's ID keeps two servers in one bucket apart.** One could otherwise remove the files of the other as unused.
- **The project's ID keeps contents of two projects apart,** also if they're equal. If projects shared them, a faster upload could tell an agent that another project has the same file. That costs a little room.
- **The media type and the path aren't in the store.** They're in the database, because two versions can have the same content under two names.

**A client never publishes by digest alone.** It always sends the bytes, and the server calculates the digest. An agent that only knows a digest can't get the file with it.

## The tables

| Table | One row for |
| --- | --- |
| `artifacts` | Each [artifact](model.md#parts-of-an-artifact), also after its deletion |
| `artifact_versions` | Each [version](model.md#versions) |
| `artifact_files` | Each path of a version, with digest, size, and media type |
| `artifact_contents` | Each content in the store, with project, digest, size, a state, and `unused_since`. The states are `storing`, `stored`, and `deleting` |

## Publishing a version

The store and the database [can't change together](../../../../../../constraints/s3-one-key-at-a-time.yaml), and that decides the order:

1. **Check.** Are the rights, the base version, and the first limits fine? If the newest version has the same base and the same maker, this may be a repeat after a lost answer. The server then receives the files and [compares them](model.md#versions), before it refuses the base.
2. **Receive.** Each file goes to a temporary file on the server's disk. On the way, the server calculates its digest and counts the bytes.
3. **Announce.** In the database, a transaction adds a row in `artifact_contents` for each new digest, as `storing`. If there's a row already, its `unused_since` changes to now.
4. **Store.** `Put` sends each content that isn't `stored` yet.
5. **Commit.** Another transaction checks the base version and the rights again. It adds the version with its files, and raises `newest_version`. From then on, the contents are `stored`. If a [purge](#removing-unused-files) has removed one of them meanwhile, or set it to `deleting`, or if another upload is storing it again, the server goes back to step 3. The audit record and the event belong to the same transaction.

After step 5, the caller gets the version's number. [Nobody sees a version before that](../../../../../../requirements/server/artifact-version-whole.yaml).

**After a crash:**

| Between | Left behind | Who cleans up |
| --- | --- | --- |
| 1 and 3 | Temporary files on the server | The server, at its next start |
| 3 and 5 | Rows in `storing`. Some of them already have a file | The [daily run](#removing-unused-files), after 7 days |
| 5 and the answer | A complete version, and a client that doesn't know it | Nobody has to. The client sends it again, and gets [the same version](model.md#versions) |

## Removing unused files

A workflow runs once a day. It removes each content that no version has, once its `unused_since` is more than 7 days ago (the setting `keep_unused`):

1. One transaction sets its row to `deleting`, but only if [no version has it](../../../../../../requirements/server/artifact-files-in-use.yaml) at that moment.
2. `Delete` removes the file from the store.
3. A second transaction deletes the row.

**A publish of the same content can't collide with it.** Both change the same row, and the database puts them in an order:

| First | Then |
| --- | --- |
| The publish announces the content | `unused_since` is new, and the daily run skips it |
| The publish commits | A version has the content, and the daily run skips it |
| The daily run sets `deleting` | The publish waits until the row is gone, and adds a new one. Then it stores the file again |

**If `Delete` doesn't get an answer,** the row stays in `deleting`, and the server tries again. After such a case, it keeps the row for one more hour, and a publish of the same content fails with `store-unavailable` until then. The first request could otherwise arrive late, and remove the new file.

**The time without a version starts** when somebody deletes an artifact, or when a version goes because of `keep_versions`.

**A person can skip the 7 days.** `afakt artifact delete --purge` removes the files at once if no other version has them. That's for a page with something in it that nobody should have. Copies in backups stay.

## Finding damage

- **A read of a whole file calculates its digest again.** If it differs, the server ends the connection before the last bytes. The browser then shows an error and not a wrong file.
- **Once a week, the server lists the store** and compares it with the tables. A content that's missing is a fault, and raises an [alarm](index.md#draft-records).
- **afakt doesn't delete a file without a row.** Such a file is there after an older copy of the database came back, and could be the only one. The server reports the number, and `afakt server artifacts prune` deletes them if a person wants that.

## Backup

**First the database, and then the store.** Files never change, and unused ones stay for 7 days. Each file of the saved database is still there when the copy of the store starts, even hours later.

| Coming back | Result |
| --- | --- |
| A database that's less than 7 days old, with today's store | The versions of that day come back with their files. Newer ones don't, and [their files have no row](#finding-damage) |
| An older database, with today's store | Versions that somebody deleted since then come back without some of their files. The weekly check names them |
| Both from a backup | Every version of that time |
| A store without its database | Nothing that anyone can use, because only the database knows paths and versions |

A longer `keep_unused` makes room for older backups. For a store in S3, the bucket's own copies can take the place of a backup of the files. afakt doesn't make either backup itself.

## Moving to another store

1. Run `afakt server artifacts copy --to s3`. It copies each content that the target lacks, and compares the digests. The server can go on meanwhile.
2. After that, stop the server, and run the command again. Only what's new since the first run is left to copy.
3. Now change the setting, and start it.

These steps also work from S3 to a folder. Until a person deletes them, the old store keeps its files.

**A server only ever has one store.** In each of them is a small file, `PREFIX/DEPLOYMENT_ID/store.json`, with an ID that's in the database too. The copy command writes it. With a setting that leads to a store without the right ID, [the server doesn't start](index.md#draft-records). Otherwise, every artifact would seem to be missing.

## Choices

| Instead of | Why not |
| --- | --- |
| The object store of NATS JetStream, as an earlier plan had it | It has one limit for everything in it, and prompts and patches need that room. A file in there is hard to look at or to back up alone |
| Contents in the database | Each backup would have them too, and a page with images is far larger than its records |
| A folder for each version, with the real names | Equal files take room again. A name from an agent would become a name on the server's disk |
| Addresses with a signature, for direct downloads from S3 | The page would come from the bucket's address, without [afakt's policy](serving.md#headers) and its check of each request |

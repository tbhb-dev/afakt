---
type: RFC Page
title: Signing and pushing
description: How a program in a workload gets a commit signed without the key, how an entry limits a push to one branch and one commit, and what neither can promise.
x-afakt-id: 01mb1m7qetekwtg68xwrhgp06f
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T19:25:34Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets, security]
sidebar: {label: Signing and pushing, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Signing and pushing

## In a workflow

An agent changes files and commits. The repository's hooks run on that commit, and then it goes to the forge. The operator decided on three workloads for that:

| Workload | Starts from | Credentials | Does |
| --- | --- | --- | --- |
| The agent's | The repository | `gitSigning`, and what the agent needs | Commits. Each commit gets a signature |
| For the hooks | A snapshot of the agent's workload | None | Runs the `pre-commit` and `pre-push` hooks on everything since the start commit |
| For the push | The same snapshot | `gitPush` for this one commit | Runs `git push --no-verify ADDRESS NEW_COMMIT:refs/heads/BRANCH` |

A **snapshot** is a copy of all lasting disks of a workload at one moment. It isn't a workspace, which prepares one disk ahead of time.

- **A failed hook sends the work back to the agent.** The push waits for a commit whose hooks pass, and each new commit gets two new workloads.
- **The workflow reads the commit's ID once,** from the agent's workload, and gives the same one to both others. An agent can make more than one commit, and this is the last.
- **Nothing from the second workload goes on.** A hook that rewrites a file has failed, because the commit doesn't have that change.
- **The command has the address, the commit, and the branch in it,** as in its entry. Without them, Git refuses to push a new branch, because the branch doesn't follow one on the forge yet.
- **The push doesn't repeat the hooks.** With `--no-verify`, Git skips `pre-push`, which has run already. The agent's workload wrote these disks, including Git's settings, so its programs can still run here. The entry lets them push only one commit, and the workflow fixed that one before the hooks ran.
- **For the hooks, afakt runs their installation again** (proposed), with a command from the project's settings. The ones in the snapshot's `.git` folder come from the agent's workload, which could have changed or removed them. In the agent's workload, afakt installs none.
- **`pre-push` gets what a real push gives it:** the remote as arguments, and the change of the branch as input.
- **A `pre-commit` hook reads the staged changes,** so the branch first goes back to the start commit, without a change of a file.
- **The [checks before the push](../../engineering/architecture/work-management/workflows/build/maker.md#before-the-push) stay,** and run before any hook, in a container of their own with an image from afakt. The one for secrets reads each commit since the start, and not only the patch. Otherwise a secret that one commit adds and a later one removes would go out with the push.

At the end, the workflow opens the pull request with the forge's API, outside any workload.

**None of this is built yet.** It needs [snapshots](../../engineering/architecture/workloads/snapshots.md), and the [build workflow](../../engineering/architecture/workloads/snapshots.md#the-build-workflow) has each step. The signed commit leaves the maker's workload in a snapshot, and no patch has to carry the signature. Neither kind is in the [first build](proxy.md#first-build).

## `gitSigning`

```yaml
credentials:
  - name: commits
    gitSigning:
      secretName: github-agent-signing
      committer: {name: Example Agent, email: agent@example.com}
```

| Field | Meaning | Without it |
| --- | --- | --- |
| `secretName` | Name of the [`ssh-key`](#the-secret-type-ssh-key) for signing | Required |
| `committer` | Name and email address for Git. GitHub shows a commit as verified only if the address belongs to the account with the key | Required |

A workload can't have two entries of this kind.

**Git signs through an SSH agent.** That's a protocol in which a program asks another one for a signature and never sees the key. Git and OpenSSH already use it, so afakt doesn't change them:

1. In each container, the guest agent offers a Unix socket and sets `SSH_AUTH_SOCK` to its path. Every user in the workload can open it.
2. Git calls `ssh-keygen`, which writes its request to the socket. Those bytes then go to the internal name `git-sign.afakt.internal`.
3. The proxy opens a stream on the [proxy-server connection](security.md#connections-to-the-server), with a [token for signatures](../0023-spiffe-identities/tokens-and-routes.md#audiences), which tells which instance asks.
4. The server checks that the instance has the entry and the right to use the secret. It records the signature, signs, and answers.

Git's options come from the guest agent too, in environment variables: `gpg.format`, `user.signingKey` with the public key, `commit.gpgSign`, and the committer. An image needs Git 2.34 or later and `ssh-keygen`.

**The agent is a part of the server,** built with the package [`golang.org/x/crypto/ssh/agent`](https://pkg.go.dev/golang.org/x/crypto/ssh/agent) (proposed). No `ssh-agent` runs anywhere. It answers only to list its key and to sign:

| Request | Answer |
| --- | --- |
| List the keys | The public key of the entry |
| Sign | A signature, if the data is in OpenSSH's [format for signatures](https://github.com/openssh/openssh-portable/blob/114b584dd7f198fb36a0b7f52266109325a5570a/PROTOCOL.sshsig) with the namespace `git` and a SHA-512 hash |
| Anything else, such as adding or removing a key, a login, or another namespace | A refusal |

The package accepts a message of 16 MiB. The server reads the length first, and refuses more than 16 KiB (proposed).

### Meaning of a signature

**A signature says that a workload with this entry asked for it.** It doesn't say that somebody checked the commit.

- **The server sees only a hash,** so it can't check the author, the message, or the files. A hostile workload can get any commit or tag signed while its instance runs. Those signatures are valid afterward too.
- **All agents of one GitHub account share its key.** For that reason, the audit ledger has a record of each signature, written before the server answers. It has the instance and its agent, if there is one, with the secret's version and the full hash. If the server can't write the record, it doesn't sign.
- **A commit leads back to its record.** Take the signature out of the commit object, hash the rest with SHA-512, and look for that hash.

### The secret type `ssh-key`

An `ssh-key` contains one private key, of the type Ed25519, ECDSA, or RSA. GitHub [supports these types](https://docs.github.com/en/authentication/connecting-to-github-with-ssh/checking-for-existing-ssh-keys), but another site may not. Azure DevOps, for example, [supports RSA for logins with SSH](https://learn.microsoft.com/en-us/azure/devops/repos/git/use-ssh-keys-to-authenticate).

`afakt secret create` can make one in either way, and so can the web UI later:

- **afakt generates the key and shows only its public half.** The private one is then never on a screen or in a file. A person can choose the type, and gets Ed25519 without a choice.
- **A person stores a key that they already have,** without a passphrase.

[RFC-0010](../0010-secret-types/types.md) covers how a secret's type defines its fields, which of them afakt may show, and how the command takes them.

A person adds the public half to the GitHub account once, as a signing key. These rules apply to it:

- **Its record says what the key is for.** Today that's only `GitSigning`, and nobody can change it later. Otherwise, a later use of SSH keys for logins would give each signing key another right.
- **A rotation has one step.** The new key signs for each instance that starts afterward. Right after the rotation, a person adds its public half to the account. Instances that already run [keep signing with the old one](../0010-secret-types/create.md#versions) until they end, because their variables name that key. Deleting the old key stops this at once. GitHub [keeps a commit verified](https://docs.github.com/en/authentication/managing-commit-signature-verification/about-commit-signature-verification) after somebody removes the old one.
- **An RSA key signs with SHA-2,** and never with SHA-1.
- **Keys on a hardware token don't work here,** because each signature needs a person at the token.

## `gitPush`

```yaml
credentials:
  - name: push
    gitPush:
      repository: https://github.com/acme/widgets.git
      branch: agent/fix-login
      oldCommit: 6f30a245448b5f4f8bde4254c5e52c1c235be737
      newCommit: 7a46bd2f638046ead8b74d8a766c32231a725861
      secretName: widgets-write
```

| Field | Meaning | Without it |
| --- | --- | --- |
| `repository` | The address of one repository over HTTPS | Required |
| `branch` | One branch, without `refs/heads/` | Required |
| `oldCommit` | The full ID of the commit that the branch has now | The branch must not exist yet |
| `newCommit` | The full ID of the commit that the branch gets | Required |
| `secretName` | A `github-token`, a `github-app`, or an `http-basic` for another forge | Required |
| `workflows` | Whether the commit may change files in `.github/workflows`. Only a `github-app` uses it | `false` |

**An entry allows one change of one branch.** The caller sets it when creating the workload. A program there can't choose another commit. The workload that makes a commit can't push it either, because nobody knows the commit's ID before.

The entry covers two requests:

| Request | Condition |
| --- | --- |
| `GET /OWNER/REPO.git/info/refs?service=git-receive-pack` | No other query |
| `POST /OWNER/REPO.git/git-receive-pack` | The body starts with this change alone |

As with reading, the name without `.git` works too. **The query keeps reading and pushing apart.** Another entry for the same repository can have a secret that only reads, and the push gets its own.

**A push may also need to read.** With `push.negotiate`, Git first asks the address for reading, `git-upload-pack`, which commits the forge has, and then sends fewer files. A `gitPush` entry doesn't cover that address. For a public repository, the read goes without a credential. A private one needs an entry that reads beside it, of the kind `githubAppInstallationToken` or `http`.

### The reason for checking a push

**A program in the push workload could use the token for something else than the one checked commit.** It could push to another branch or force a push. It could also delete a branch, or push a commit that nobody checked. GitHub can't limit a token to a branch or a commit, and each push goes to the same address. Only the list at the start of a push tells them apart.

**The proxy doesn't need to read the files.** The commit's ID covers its content, and GitHub checks that.

### The start of a push

Git's request begins with a list of the changes, and the files come after it. The proxy reads the list, decides, and only then sends the push to the forge. It accepts:

- lines `shallow COMMIT`, which Git sends from a shallow clone,
- then one change, with the entry's old commit, new commit, and branch. For a new branch, the old commit is all zeros,
- or an empty list of four bytes, `0000`. Git sends that first when a push is large.

It refuses everything else with `403`. That covers a second change, a tag, a deletion, options for the push, a signed push, a compressed body, and a list of more than 64 KiB. Then come the files, which it passes on without reading them or holding them in memory. By default, the [limits](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload) are 2 GiB and an hour, and people can set both. They only keep a push from holding a connection forever. GitHub itself [refuses a push of more than 2 GiB](https://docs.github.com/en/get-started/using-git/troubleshooting-the-2-gb-push-limit).

**The forge checks the old commit too.** If the branch has moved meanwhile, it refuses the push. For the same reason, nobody can use the entry a second time, unless somebody sets the branch back.

A `github-app` requests a token with `contents: write` for this one repository. For files in `.github/workflows`, GitHub's documentation [asks for the Workflows permission too](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/choosing-permissions-for-a-github-app). An entry with `workflows: true` requests it (proposed). The caller decides that for each push.

### Gaps of the limit

- **The result of the hooks can be wrong.** They run code from the commit, so a hostile commit can make them pass. It can't push itself, because that workload doesn't have a credential. CI and a review guard the main branch, as they do today.
- **afakt doesn't check the author, or the files.** The commit's ID fixes both, but the checks before the push see only what a workload shows them. A hostile one can show other files.
- **The pushed files can have objects that the commit doesn't need.** No branch points to them.
- **A token that may write contents can also move a branch without a push,** through GitHub's [REST API](https://docs.github.com/en/rest/git/refs#update-a-reference) or its [GraphQL API](https://docs.github.com/en/graphql/reference/git#mutation-updateref). The check of a push doesn't see such a request. For that reason, the push workload doesn't get an entry for the API beside `gitPush`.

## Logins with SSH

The same way fits a later kind for logins: an agent runs `ssh`, and the server signs. The request for a login has the user and the host's key in it. With that, an entry could allow only the hosts in a list. A [trial](trials.md#trials-for-this-rfc) of that worked. afakt wouldn't see what happens after the login, and that needs a design of its own.

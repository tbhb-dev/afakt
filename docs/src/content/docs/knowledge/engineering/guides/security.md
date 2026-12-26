---
type: Guide
title: How to check for secrets
description: What each scan for secrets reads, how to scan your own commits, and what to do after a push with a secret.
x-afakt-id: 01mamnx9rze84v7jcdbexjenj7
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T18:44:42Z"
  x-afakt-contributors:
    - role: generated
      harness: codex:0.171.0
      model: openai:gpt-6.3-astra
      surface: exec
      session: sha-256-64:2b07a329f38533b4
      at: "2026-12-23T23:07:57Z"
---

# How to check for secrets

The [security rules](../../../../../rules/engineering/security.yaml) cite two scans for secrets. This page says what each one reads.

## Files and commits

Both scans use `.gitleaks.toml`. `//:gitleaks_test` reads the files at the head. In CI, `//:gitleaks_history_test` reads each new commit of a pull request, a merge group, or a push to `main`, so it also finds a secret that a later commit removed. It skips binary files, `vendor/`, lines marked `gitleaks:allow`, and what `.gitleaks.toml` allows.

To scan the commits of your branch before a push, run these commands:

```sh
base=$(git merge-base origin/main HEAD)
bazelisk test //:gitleaks_history_test --test_env=GITLEAKS_HISTORY_RANGE="$base..$(git rev-parse HEAD)"
```

## After a push with a secret

The repository is public, so a pushed secret is public too. Replace the credential, even if its commit is gone.

## Workflows

`//ci/workflows:zizmor_test` looks for unsafe patterns in workflows. It doesn't match action versions to advisories.

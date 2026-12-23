---
type: CLI Reference
title: afakt-launch(8)
sidebar:
  label: afakt-launch
  order: 100
description: The program that becomes a container's command.
tags: [afakt, cli]
status: stable
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    surface: cli
    at: "2026-12-23T12:00:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-launch(8)

## Name

afakt-launch - become the command of a container

## Synopsis

```text
afakt-launch REQUEST
```

## Description

A static Linux program that needs no file from a container image. It takes one request, sets up what the command needs, and replaces itself with the command by `execve`. The command keeps the process ID, the user, the environment, and the input and output of the launcher. No other open file reaches it.

The VM image has the launcher as `/sbin/afakt-launch`. Nothing in afakt starts it yet.

`REQUEST` is one JSON object. Both members are required, and any other member is an error.

`dir`
: The working folder of the command.

`command`
: The program and its arguments, as a list of strings. A program name without a slash is looked up in `PATH`, as a shell does it.

## Exit status

If the command starts, its exit status is the only one. Otherwise, the launcher writes one line on standard error and exits with one of these:

`125`
: The launcher failed, for example because the request is invalid or the working folder can't be entered.

`126`
: The program exists, but can't run.

`127`
: The program or the working folder doesn't exist.

## Examples

```console
$ afakt-launch '{"dir":"/tmp","command":["pwd"]}'
/tmp
```

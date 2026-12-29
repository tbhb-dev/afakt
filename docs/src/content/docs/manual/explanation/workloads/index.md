---
type: Overview
title: "Local workloads"
sidebar:
  label: Overview
  order: 1
description: The programs that make up a workload on your Mac, what each one does, and why they're separate.
tags: [afakt, workloads]
status: stable
updated: "2026-12-25"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Local workloads

A workload is a place to run commands that you don't want to run directly on your computer. It's a small Linux virtual machine with one container in it. Your commands run in the container. They can't see your files. By default, they can connect to public addresses on the internet. Connections to your computer and to private networks fail. Pass `--allow-private ADDRESS:PORT` to [`create`](../../reference/commands/afakt/afakt-workload-create.1.md#options) or [`run`](../../reference/commands/afakt/afakt-workload-run.1.md#options) to allow one workload to reach a specific private IPv4 address and port, except your computer's own addresses. With an LLM profile, they can also use a model, through the afakt server.

This page introduces the parts. [`afakt workload`](../../reference/commands/afakt/afakt-workload.1.md) describes the commands themselves.

## The parts

![On your Mac, the afakt command connects to afakt-workload, the supervisor, over a control socket. From there, one virtual socket goes into the virtual machine, to afakt-guest-init. The guest init has containerd run your command in a container, which also has /workspace. Your files are on your Mac, outside the virtual machine, and nothing connects the two.](./parts.diagram.svg)

| Part | What it does |
| --- | --- |
| `afakt` | Prepares the images and starts the supervisor. Later, it passes your commands on |
| `afakt-workload`, the supervisor | Runs one virtual machine and connects `afakt` to it. It also makes the workload's connections |
| Virtual machine | Runs its own Linux kernel. It has 4 virtual CPUs, and 6 GiB of memory |
| `afakt-guest-init`, the guest init | Runs as the first process in the virtual machine, and carries out the supervisor's requests. When it starts, it signs in to the supervisor with a certificate for this boot |
| containerd | Starts the container and each command in it |
| Container | Holds Alpine Linux, with bash and Git, and your commands |

`afakt` runs for one command at a time. When the container's main process ends, the supervisor stops the virtual machine and keeps the disks and exit status on the Mac. Use `run --rm` to delete them at shutdown.

## The image in the virtual machine

Before the boot, `afakt` unpacks the container image on your computer into a read-only disk. It keeps that disk in the cache, so the next workload with the same image starts without this step. The guest lays its scratch disk over the image disk, which your command and its changes don't alter, and starts the container there.

## What happens when you run a command

Suppose that you run `afakt workload exec --local ID -- ls`. The first three steps have the same numbers in the diagram:

1. From the ID, `afakt` finds the workload's folder and checks for a saved exit status. For a running workload, it connects to the supervisor's [control socket](../../reference/commands/afakt/afakt-workload.1.md#files) under the user's temporary directory.
2. The supervisor checks the request, and passes it on to the guest init over the connection that the guest made when it started.
3. There, the guest init has containerd start `ls` in the container, as user 1000.
4. On the way back, the supervisor also checks the output and the exit status. `afakt` prints the output and exits with that status.

Between commands, the container stays up. Unless you gave [`create`](../../reference/commands/afakt/afakt-workload-create.1.md) or [`run`](../../reference/commands/afakt/afakt-workload-run.1.md) a command, its main process only waits. A process that you leave in the background keeps running after `exec` returns.

## Connections to the internet

Programs in a workload use the internet over TCP as on any computer, and you don't have to set up a proxy or anything else for that, even though the virtual machine has no network interface. Here's how:

1. A program looks up a name, such as `example.com`. It gets a made-up address that stands for the name, from the guest init, and your Mac doesn't hear about it.
2. When the program connects to that address, the guest init catches the connection. It passes the name and the port to the supervisor over the connection that it already has.
3. On your Mac, the supervisor looks the name up and checks each address. If each one is public and outside your Mac's own networks, or is a target that you allowed, it connects. Encrypted traffic stays encrypted from the program to the site.

A connection to an IP address takes the same way, with the address in place of the name. You don't need an LLM profile or a server for it.

- **The image brings the tools.** The programs and the certificates of public certificate authorities (CA roots) have to be in the image. The Alpine image has bash, Git, and the CA roots, and no curl.
- **A failure shows late.** A name that doesn't exist gets a made-up address too. The connection opens and then resets, without a reason. The same happens if the address isn't public or the server doesn't accept the connection.
- **Only TCP gets out.** UDP and `ping` fail. A lookup of another record type, such as `TXT`, `MX`, or `SRV`, returns no records.
- **Limits apply.** A workload has at most 64 open connections. afakt doesn't end an idle one, but resets one whose program doesn't read for 2 minutes while data waits. [`afakt workload`](../../reference/commands/afakt/afakt-workload.1.md#known-limits) lists the limits and describes the logs.
- **Data can leave.** A program can send [everything that it can read](../../../knowledge/engineering/security/threats/data-sent-out-by-a-guest.md) in the workload to any public server. That includes a copy of your repository. afakt doesn't check what it sends.

If a connection fails, see [A workload can't reach a server](../../../knowledge/engineering/faults/destination-unreachable.md). If a program refuses a certificate because of its dates, see [A guest's clock is wrong](../../../knowledge/engineering/faults/guest-clock-wrong.md).

## Requests to a model

`afakt workload create --local --llm-profile primary --image REF` starts a workload whose programs can use a model. If the image has Claude Code, it works there without other settings. These requests take a way of their own, apart from the connections to the internet:

1. Claude Code connects to `llm.afakt.internal`. In the guest, `afakt-guest-init` catches that connection, and passes it to the supervisor over the connection that it already has.
2. Only this name on port 443 gets to the model proxy in the supervisor. It has a certificate for the name, made for this workload.
3. Your afakt server gets the request from the supervisor, with the workload's ID and the LLM profile. A program in the workload can't change either.
4. There, the credential takes the place of the program's placeholder, and the request goes to the model provider of the LLM profile: `api.anthropic.com` for `claude-code`, and `chatgpt.com` for `codex`. For `codex`, the ID of the ChatGPT account goes with it. An answer comes back the same way.

That way, afakt never gives the credential to the virtual machine or its supervisor. It doesn't check what a request contains, so a program can send the provider [everything that it can read](../../../knowledge/engineering/security/threats/data-sent-out-by-a-guest.md) in the workload. If the server stops, the workload keeps running, and its requests work again once the server is back.

## Why there's a supervisor for each workload

`afakt` exits as soon as your command ends, but a virtual machine on macOS lives only as long as the process that created it. For that reason, `afakt workload create` starts a separate process for the virtual machine, and that process keeps running after you close the terminal. With `afakt workload run`, it also watches the `afakt` that waits for the command. If that one goes first, the supervisor stops the command, and also deletes the workload if the command hasn't started yet. With [`run -it`](../../reference/commands/afakt/afakt-workload-run.1.md#with-a-terminal), the command works in your terminal like a program on your Mac.

Each workload has its own supervisor. If one crashes, only its workload stops.

When the workload's main process exits, the supervisor sends any remaining output and the status to the attached client, then stops its virtual machine. It also stops when someone asks, when the virtual machine has ended, or when the guest closes its connection. Silence alone never does, because the guest holds your running work and connects only once for each boot. Instead, the supervisor logs that the guest doesn't answer. A command that already runs waits until it does, and a new `exec` or `shell` fails after 60 seconds.

## Why there's a container in the virtual machine

- **The virtual machine protects your Mac.** The guest has its own kernel, and there's no shared folder or network interface between the two. To get at your files, a command has to break out of the virtual machine.
- **The container gives your commands a place of their own.** They see Alpine Linux and `/workspace`. The guest's own system, with containerd and the guest init, stays outside.

afakt treats everything in the virtual machine as untrusted, even its root user. The [threat model](../../../knowledge/engineering/security/threat-model/index.md) describes what an attacker could try there, and the [controls](../../../knowledge/engineering/security/controls/index.md) describe what stops them.

## Where it runs

Local workloads use Apple's Virtualization framework on macOS and Cloud Hypervisor on Linux amd64. No worker takes part. On both systems, the afakt server's LLM gateway passes on model requests for workloads with a ready LLM profile. On macOS, the server also downloads and checks [afakt's private image](../../reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image). Everything a workload needs is in a folder of your own account, and deleting the workload removes its part of that folder.

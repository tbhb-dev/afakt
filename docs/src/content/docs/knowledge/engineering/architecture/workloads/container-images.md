---
type: Architecture
title: Container images
description: The images that containers start from. Covers the images that afakt makes, a project's own, harnesses, the way from a registry to a container, and trusted certificates.
x-afakt-id: 01mag7azsqeavagytvnafszhd8
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:32:22Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:32:22Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Container images

Every container starts with the files of an image: a Linux distribution, tools, and often a program to run. This page describes the images that afakt makes, how a project builds on them, and how the files of an image get into a virtual machine.

**The guest never downloads its own images.** The worker does that on the host and checks the digests. The files then go to the guest as a disk. A container starts without a download, and the guest doesn't need access to a registry.

[Workload model](model.md) defines the terms. The [guest image](vm-images.md) is something else: it has the kernel and afakt's own programs.

![An image comes from a registry. The worker downloads it by digest into its cache and checks each layer. A small virtual machine turns the layers into one read-only file. That's a disk for the workload's virtual machine. In the guest, a container gets that disk with a writable layer on top. The harness of an agent and the certificates come separately and don't change the image.](./container-images.d2)

## Choice of an image

Any Linux image for the host's CPU works, including the ones of other people. The spec has it in the container's `image` field, or `afakt workload run` gets it as an argument.

| Image | When |
| --- | --- |
| `base-ubuntu`, from afakt | The default. It has Ubuntu 26.04, and most tools work there |
| `base-alpine`, from afakt | For a small image. It has Alpine 3.25, and not every tool works there |
| A project's own image | If the project needs more tools. It can start from one of afakt's, or from any other |
| Any published image | For a database or another service |

An image doesn't need a shell, an init program, or anything from afakt. `afakt-container-init` [comes from outside](container-init.md).

**For agents, there's one condition:** a build of the agent's harness has to exist for the image's C library. Ubuntu has `glibc`, and Alpine has `musl`. If there's none, the server refuses the launch with a reason. afakt doesn't use a compatibility layer.

### Alpine

| Topic | On Alpine |
| --- | --- |
| Browsers | Playwright [doesn't support it](https://playwright.dev/docs/docker). afakt has no browser layer for it. Use `base-ubuntu` |
| Python | Wheels for `glibc` don't install. The project needs wheels for `musl`, or builds from source |
| Node.js | Native add-ons need a build for `musl` |
| Claude Code | Needs [a build for `musl`, and `bash` or `zsh`](https://code.claude.com/docs/en/setup). `base-alpine` has `bash` for that reason |

`base-alpine` follows the newest stable branch, and moves to a new one within one release (proposed).

## Parents

The images from afakt are **parents**: others build on them. Their source is in `images/base-ubuntu` and `images/base-alpine`. Each has layers, and a project only takes the ones that it needs:

| Layer | Contents |
| --- | --- |
| Minimal | The distribution, certificates, `bash`, the `af` command, and the run user with ID 1000. No compilers, and no secrets |
| Development | Git and curl |
| Build | `make`, a C compiler, and header files |
| Language, one each | Go, Node.js, Python with uv, or Rust. Each is in a folder with its version |
| Browser, only on Ubuntu | Playwright with its browsers, in `/opt` |

**Nobody has to wait for tools that they don't use.** A project in Go doesn't need Rust. An image with everything is much larger than the minimal one:

| Image | Download | On disk |
| --- | --- | --- |
| Ubuntu, minimal | 42 MB | 107 to 127 MB |
| Ubuntu, with all languages | 556 to 611 MB | 1,587 to 1,681 MB |
| Alpine, minimal | 4 MB | 9 MB |
| Alpine, with all languages | 536 to 555 MB | 1,448 to 1,510 MB |

The numbers come from test builds for both CPU types. Expect the final layers to differ a little.

- **The run user has the same name on both** (proposed): `run`, with `/home/run` as its home folder and `bash` as its shell. Ubuntu's own image already has a user with ID 1000, `ubuntu`, and the parent renames it.
- **Go has a fixed version from its own project,** because the versions of the distributions are far apart.
- **Browsers run without their own sandbox.** [Container hardening](container-hardening.md) has the reason.

### Build

A build has to give the same result a year later. For that, afakt pins each input:

| Input | Pinned by |
| --- | --- |
| Ubuntu's packages | A date on [snapshot.ubuntu.com](https://snapshot.ubuntu.com/), and the SHA-256 of each package |
| Alpine's packages | A list with the address and the SHA-256 of each package. Alpine has no archive of past states, so afakt keeps a copy of the files |
| Tools from elsewhere | Version and SHA-256 |

In Bazel, each parent has these targets (proposed):

| Target | Result |
| --- | --- |
| `:lock` | The list of packages |
| `:minimal_ARCH`, `:dev_ARCH` | The minimal image, and the one with the development and build layers |
| `:LANGUAGE_ARCH` | The layer of one language |
| `:index` | One image for both CPU types |
| `:sbom` | The list of all software in it, in the SPDX format |
| `:run_test_ARCH` | A test that starts the images in a real workload, as the run user, with one turn of each harness and the check of the certificates |
| `:publish` | Upload, signature, and attestations |

**Before a release,** both CPU types have to pass the test, and a scan looks for known security problems. CI signs each image with [`cosign`](https://docs.sigstore.dev/cosign/signing/overview/). The signature covers the digest. Two more signed files state the software in the image and the origin of the build.

**How often:** the parents get a new build each day, and at once for an urgent fix. A tag moves to a new digest only after the tests.

### Harnesses

The program that runs an agent, such as Claude Code or Codex, isn't part of any parent. afakt has an image layer for each harness and CPU type. It takes the vendor's file and checks it against the vendor's hash.

- **For each launch, the guest agent mounts the harness** in the container as `/.afakt/harness`, read-only. The host attaches it as a disk of its own.
- **It isn't part of the container's root,** because a container stays and launches change. A new launch can bring another harness or a new version, without a new container.
- **Only Claude Code has a build for each C library.** Codex and `agy` are static, and one file works everywhere.
- **afakt turns off their automatic updates.** Otherwise, a launch could run another version than the one in its record. The settings are `DISABLE_AUTOUPDATER=1` for Claude Code, `check_for_update_on_startup = false` for Codex, and `AGY_CLI_DISABLE_AUTO_UPDATE=1` for `agy`.
- **Once a week, afakt takes the new versions,** and security fixes on the same day (proposed). Before that, each has to finish one turn on each CPU type.
- **Credentials are never in a layer.** [Workload identity](identity.md) says how an agent gets access to a model.

## A project's own image

```dockerfile
FROM ghcr.io/tbhb-dev/afakt-base-ubuntu@sha256:…
RUN apt-get update && apt-get install -y postgresql-client
```

1. The project has a Dockerfile, which starts from a parent by digest.
2. The build runs in a workload with the [Docker add-on](add-ons.md), or in the project's own CI.
3. The result goes to the server's registry, or to another one.
4. The spec refers to it.

**An image that doesn't start from a parent works too** (proposed). afakt adds the run user, the certificates, and its own programs from outside. If the tools of the image are in a folder such as `/nix`, an agent can't read them yet. [Container hardening](container-hardening.md) has that question.

**A build is the place for root.** An agent can't install packages with `apt-get`, because its root filesystem is read-only.

## From the registry to the container

| Step | Who | What happens |
| --- | --- | --- |
| 1 | Server | Turns the tag into a digest, once, when it accepts the spec. It picks the host's CPU type, and records the digest |
| 2 | Worker | Looks for the finished disk in its cache |
| 3 | Worker | Downloads each part by digest, if the disk is missing. A part only gets its final name in the cache after the check |
| 4 | Worker | Has the layers unpacked into one file with the [Enhanced Read-Only File System (EROFS)](https://docs.kernel.org/filesystems/erofs.html) |
| 5 | Supervisor | Attaches the file to the virtual machine as a disk, before it boots |
| 6 | Guest agent | Mounts it. containerd uses it as the lower layer of the container's root |

- **With `--local`,** `afakt` does the steps of the server and the worker. It uses the cache of the user.
- **A tag can't change a running workload.** A workload that comes back from a park uses the recorded digest, not the tag. `create` is the moment for a newer image.
- **Containers with the same image share the disk.** Workloads on one host can share it too, because nobody can write to it. [Windows VMM](windows-vmm.md) has the exception.
- **On a warm host, this saves about 7 seconds.** In a test on macOS, the first command ran after about 4.9 seconds with a finished disk, and after 11.5 to 13.3 seconds with a download in the guest.

### Unpacking

Somebody else made the archives with the layers. If the program that unpacks them has a bug, a hostile archive could take over the host. For that reason, a small virtual machine without a network does it (proposed). One of its disks has the layers, and `mkfs.erofs` writes the result to an empty second one. After each image, the worker destroys this machine.

This also works the same on each system. macOS and Windows have no `mkfs.erofs`.

The program keeps owners, permissions, and links. The image's settings, such as `Env`, `User`, `Entrypoint`, and `Cmd`, aren't files. The host reads them from the image's configuration, and [sends what's needed](container-init.md) to the guest.

### Cache

| Kind | Key | Used by |
| --- | --- | --- |
| Downloaded layers | Their digest | Unpacking |
| Finished disks for images and harnesses | The digest of all layers in order, with the CPU type | Virtual machines |
| Toolchain snapshots | The toolchain, the project's lock file, the CPU type, and the C library | [Image volumes](container-filesystem.md) |

- **The worker has a limit in bytes.** When it's full, the parts that nobody used for the longest time go first. A disk that's attached to a virtual machine always stays.
- **The cache is a folder, and not a registry.** Only the worker writes to it.
- **A toolchain snapshot only goes to containers with the same C library,** because compiled packages for `glibc` don't work with `musl`.
- **Workers prepare new parents in advance.** The first launch with one then starts as fast as later ones.

### Downloads that remain in the guest

| Download | Where it goes |
| --- | --- |
| `docker pull` in a workload with the Docker add-on | Through the workload's own network, with its [policies](network-policies.md). afakt doesn't cache it |
| The toolbox for [`afakt workload debug`](command-execution.md) | It doesn't need a download. The host attaches a disk from its cache while the workload runs |
| `debug --image REF` with another image | The worker downloads and unpacks it first. That takes longer, and the same checks apply |

## Certificates

To add a credential to a request, the host [ends the encryption itself](network-credentials.md). The program in the container then sees a certificate from the workload's own certificate authority. If that authority isn't in the program's list, the connection fails.

**Each workload has an authority of its own.** The supervisor makes it, and the key only exists in its memory. [Workload identity](identity.md) describes it. The guest gets the public certificate with its boot files. No image has it, because it's a different one for each workload.

Programs look for certificates in different places. The guest agent prepares each place before a container starts:

| Place | What the guest agent does | For |
| --- | --- | --- |
| The guest's own list | Adds the certificate at boot | containerd, Docker, and Git in the guest |
| The image's list, `/etc/ssl/certs/ca-certificates.crt` in both parents | Makes a file with the image's certificates and the new one, and mounts it over the original, read-only | Most programs. On Alpine, `/etc/ssl/cert.pem` is a link to it |
| `/.afakt/ca/afakt.pem` | The certificate by itself, for the variables in the next table | Programs with a list of their own |
| `~/.pki/nssdb` | Creates the database, and adds the certificate with the trust `C,,` | Chromium |
| A copy of Java's `cacerts` | Adds the certificate, if the image has Java. `JAVA_TOOL_OPTIONS` points to the copy | Java |

These files are in memory, in the guest's `/run/afakt/ca`, so the image itself doesn't change. Chromium's database is the exception. It's in the home folder, which a [park](lifecycle.md) keeps, while the next workload has another authority. For that reason, the guest agent replaces the certificate there at each start (proposed). If an image has no list, it gets a new file at the usual path.

`afakt-container-init` sets these variables for each task:

| Variable | Read by |
| --- | --- |
| `SSL_CERT_FILE` | OpenSSL, Go, `gh`, Codex |
| `NODE_EXTRA_CA_CERTS` | Node.js, npm, Claude Code |
| `GIT_SSL_CAINFO` | Git |
| `CURL_CA_BUNDLE` | curl |
| `PIP_CERT`, `REQUESTS_CA_BUNDLE` | pip, and Python programs with `requests` |
| `UV_NATIVE_TLS=true` | uv |
| `CARGO_HTTP_CAINFO` | Cargo |
| `CLOUDSDK_CORE_CUSTOM_CA_CERTS_FILE` | `gcloud` |
| `AWS_CA_BUNDLE` | The command-line client of Amazon Web Services |

`NODE_EXTRA_CA_CERTS` has the file with the one certificate, because Node.js adds it to its own. The others have the full list, because these programs use it instead of theirs.

- **A variable in the spec comes later** and replaces afakt's. Whoever sets `SSL_CERT_FILE` has to include the certificate.
- **No program gets an option that turns the check off.** Such a setting would accept any certificate.
- **A test proves both directions.** For each new parent, every tool in the table connects to a server with a certificate of the authority, which has to work. It then connects to one with an unknown certificate, which has to fail.
- **Programs with a fixed certificate** can't work through such a connection. For their destinations, the host passes the encrypted connection on without looking into it.

## When something fails

| Situation | Result |
| --- | --- |
| The registry has no such image, or no build for the CPU type | `create` fails with the reference |
| The registry doesn't answer | The worker uses its cache, if it has the digest. If not, `create` fails |
| A part doesn't match its digest | The worker deletes it and downloads it once more. After that, `create` fails |
| Unpacking fails, or takes too long | `create` fails. The small virtual machine is gone, and nothing gets into the cache |
| The harness has no build for the image's C library | The server refuses the launch |
| The disk isn't in the guest | `image_not_attached` from `container.create`. This is a bug in afakt |
| A program doesn't trust the host's certificate | An error such as `unable to get local issuer certificate`. The program has its own list, and needs a setting of its own |

## In the first iteration

| Topic | Now |
| --- | --- |
| Parents | The images of Ubuntu and Alpine by digest, with the `af` command on top. CI publishes them as `afakt-base-ubuntu` and `afakt-base-alpine` on GitHub's registry, `ghcr.io` |
| Local workloads | Always Alpine |
| Way into the guest | The guest downloads the image with `ctr images pull`, through a mirror on `127.0.0.1:29174` that the host serves |
| Unpacking | In the guest, at each start, onto the scratch disk |
| Layers, harness disks, toolchain snapshots | None |
| Certificates | Only the ones of the image. The host doesn't end encryption yet |

[How local workloads work](../../../../explanation/workloads/index.md) describes the path of the image today.

## Open questions

- **Where does afakt unpack layers?** The recommendation is a small virtual machine on each worker. containerd in the guest can also [do it](https://github.com/containerd/containerd/blob/fcd43222d6b07379a4be9786bda52438f0dd16a1/docs/snapshotters/erofs.md). The project calls that experimental, and the guest would have to download the image. CI could do it for afakt's own images, but not for the ones of others.
- **Are images allowed that don't start from a parent?** The recommendation is yes. Everything that afakt needs comes from outside the image.
- **Which images does `debug --image` accept?** The recommendation is any image that a container could use, with a message that it takes longer. A list of finished ones would be faster, and too strict for an emergency.
- **Where do the parents live in the end?** Today they're on `ghcr.io`. The recommendation is to stay there, because a public project needs a public registry. The server's registry can keep a copy.
- **Do the certificate settings work with today's versions?** The tests ran on Alpine, and used older versions of the harnesses. They have to run again on both parents. For uv, the name of the variable may have changed.

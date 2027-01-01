---
type: Architecture
title: Container images
description: The images that containers start from. Covers afakt's base images with the agents in them, private packages, a project's own images, the path from a registry to a container, and trusted certificates.
x-afakt-id: 01mag7azsqeavagytvnafszhd8
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.346
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-24T08:13:19Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 12}
x-afakt-paths:
  - internal/adapter/outbound/imagecache/
  - internal/adapter/outbound/imagedisk/
  - internal/modules/workloads/internal/adapters/imagecache/
  - internal/modules/workloads/internal/adapters/imagedisk/
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/image-space-limit.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/create-from-image.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/image-digest.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/image-for-other-processor.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/no-container-image.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/no-extra-programs.yaml
    - ../../../../../../constraints/github-private-images.yaml
    - ../../../../../../constraints/github-public-package.yaml
    - ../../security/controls/image-digests.md
    - ../../security/controls/packages-token-stays-with-github.md
    - ../../security/controls/private-image-signature.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Container images

Containers start from the files of an image: a Linux distribution, tools, and often a program to run. This page covers afakt's images, how afakt adds agents, how projects build on those images, and how their files get into a virtual machine.

**Guests never download their own images.** Instead, the host passes the files to the guest as a disk, after it has checked their digests. Guests don't need registry access.

**afakt's base images for agents include Claude Code, Codex, and Antigravity, and are private.** Pulling one requires a sign-in, which the server performs using a classic GitHub token that never leaves the server. No command or worker receives a credential for images.

[Workload model](model.md) defines the terms. For the kernel and afakt's own programs, see the [VM image](vm-images.md).

![The worker downloads public images. For the private image, the server checks the signature before downloading it into its cache by digest. A named worker gets those files from the server over the worker API, at the address from its join and with its certificate, and checks each one against its digest. In a small virtual machine, cached layers become a read-only disk for the workload. Its container gets a writable layer on top and receives its certificates separately.](./container-images.d2)

## Choice of an image

Any Linux image for the host's CPU works, including third-party ones. Specify it in the container's `image` field, or pass it to `afakt workload run`.

| Image | When |
| --- | --- |
| `base-ubuntu`, from afakt | The default, unless a launcher chooses another one (proposed). It has Ubuntu 26.04, and most tools work there |
| `base-alpine`, from afakt | For a small image. It has Alpine 3.25, and not every tool works there |
| The image with the agents, from afakt | For a workload that runs an agent. It has Ubuntu 26.04. See [Images with agents](#images-with-agents) |
| A project's own image | If the project needs more tools. It can start from one of afakt's, or from any other |
| Any published image | For a database or another service |

Images don't need a shell, an init program, or anything from afakt. afakt puts two programs into the container, the launcher and `catatonit`. Both [come from outside](container-init.md#afakts-files-in-a-container).

**For agents, there's one condition:** the agent's harness has to be in the image. If it isn't, the server refuses to create the task or conversation, with a reason.

### Alpine

| Topic | On Alpine |
| --- | --- |
| Browsers | Playwright [doesn't support it](https://playwright.dev/docs/docker). afakt has no browser layer for it. Use `base-ubuntu` |
| Python | Wheels for `glibc` don't install. The project needs wheels for `musl`, or builds from source |
| Node.js | Native add-ons need a build for `musl` |
| Claude Code | Needs [a build for `musl`, and `bash` or `zsh`](https://code.claude.com/docs/en/setup). `base-alpine` has `bash` for that reason |
| Development containers | Some of their add-on scripts, the Features, expect GNU tools |

`base-alpine` follows the newest stable branch, and moves to a new one within one release (proposed). Alpine starts a branch about twice a year. It maintains the main packages of 3.25 until November 2028, but the community packages only until the next branch. Go and npm are community packages. Ubuntu 26.04 gets standard maintenance until May 2031.

## Base images

Others build on the images from afakt. Their source is in `images/base-ubuntu` and `images/base-alpine`, and the ones without agents are public today on GitHub's registry, `ghcr.io`. The agents layer takes the private image by default, and every other workload gets the public one (proposed). Each has layers, and a project only takes the ones that it needs:

| Layer | Contents |
| --- | --- |
| Minimal | The distribution, certificates, `bash`, the `af` command, and the run user with ID 1000. No compilers, and no secrets |
| Development | Git and curl |
| Build | `make`, a C compiler, and header files |
| Language, one each | Go, Node.js, Python with uv, or Rust. Each is in a folder with its version |
| Browser, only on Ubuntu | Playwright with its browsers, in `/opt`. `PLAYWRIGHT_BROWSERS_PATH` points there. The layer changes with the version of the browsers |
| Agents, in private images only | Claude Code, Codex, and Antigravity. See [Images with agents](#images-with-agents) |

**Nobody has to wait for tools that they don't use.** A project in Go doesn't need Rust. An image with everything is much larger than the minimal one:

| Image | Download | On disk |
| --- | --- | --- |
| Ubuntu, minimal | 42 MB | 107 to 127 MB |
| Ubuntu, with all languages | 556 to 611 MB | 1,587 to 1,681 MB |
| Alpine, minimal | 4 MB | 9 MB |
| Alpine, with all languages | 536 to 555 MB | 1,448 to 1,510 MB |

The numbers come from test builds for both CPU types. Expect the final layers to differ a little. Adding those agents increases disk size by about 940 MB and download size by 423 to 430 MB.

- **The run user has the same name on both** (proposed): `run`, with `/home/run` as its home folder and `bash` as its shell. Ubuntu's own image already has a user with ID 1000, `ubuntu`, and `base-ubuntu` renames it.
- **Certificates are in the minimal layer,** because Ubuntu's own image has none.
- **Go has a fixed version from its own project,** because the versions of the distributions are far apart.
- **Browsers run without their own sandbox.** [Container hardening](container-hardening.md) has the reason.

### Build

A build has to give the same result a year later. For that, afakt pins each input:

| Input | Pinned by |
| --- | --- |
| Ubuntu's packages | A date on [snapshot.ubuntu.com](https://snapshot.ubuntu.com/), and the SHA-256 of each package |
| Alpine's packages | A list with the address and the SHA-256 of each package. Alpine has no archive of past states, so afakt keeps a copy of the files |
| Tools from elsewhere | Version and SHA-256 |
| An image that the build starts from | Its digest. The build checks who published it, if the publisher signs. The official images of Docker have a list of software, but no signature |

In Bazel, each base image has these targets (proposed):

| Target | Result |
| --- | --- |
| `:lock` | The list of packages, with the address and the SHA-256 of each |
| `:minimal_ARCH`, `:dev_ARCH` | The minimal image, and the one with the development and build layers |
| `:agents_ARCH` | The image with the agents. It never gets into the public build cache |
| `:LANGUAGE_ARCH` | The layer of one language |
| `:index` | One image for both CPU types |
| `:sbom` | The list of all software in it, in the SPDX format |
| `:run_test_ARCH` | A test that starts the images in a real workload, as the run user, with the check of the certificates. For the images with agents, one turn of each harness against a stand-in for the model |
| `:publish` | Upload, signature, and attestations |

**Before a release,** both CPU types have to pass the test, and a scan looks for known security problems (proposed). CI signs each image with [`cosign`](https://docs.sigstore.dev/cosign/signing/overview/). The signature covers the digest. Two more signed files state the software in the image and the origin of the build (proposed).

**How often:** the base images get a new build each day, and at once for an urgent fix (proposed). Today, only a push to `main` builds them. A tag moves to a new digest only after the tests.

## Images with agents

The image with the harnesses is a workload image like any other. [The image with the harnesses](../agents/execution.md#the-image-with-the-harnesses) says what's in it and why. This page says how afakt publishes it.

### Private packages

The images with agents are private packages on GitHub's registry, `ghcr.io`, for now. A registry of afakt's own can replace it later, and nothing waits for that.

**This repository doesn't publish them.** Because it's public, any package its workflows create is public too. GitHub can't make a public package private again. Image sources stay here, and CI tests `images/workload-agents` on both CPU types without publishing it, while a separate private repository checks this one out to build and publish those images.

- **A workflow here names such an image only to run its two tests,** and a test checks that.
- **The image doesn't go into a public build cache.** Its targets are `manual` and `no-remote-cache`.
- **The images need package names of their own** (proposed), such as `afakt-agents-ubuntu`. Three packages (`afakt-base-ubuntu`, `afakt-base-alpine`, and `afakt-workload-alpine`) are public already. The last one holds only `base-alpine`, with no agent.
- **Forks of this repository don't get access,** because the packages don't belong to it.
- **Storage and traffic of the registry are free at the moment.** GitHub gives a month's notice before changing that.

### Signature of the private image

The private repository's workflow signs `ghcr.io/tbhb-dev/afakt-workload-agents` with `cosign`. [`sigstore`](https://docs.sigstore.dev/about/overview/) confirms which workflow that was. There's no key to keep. The registry stores each signature beside the image, as a manifest that refers to the image's digest.

On `main`, the server's `POST /api/v1/image-pulls` route [pulls the private image](#sign-in-to-a-private-registry) on a Mac and always checks the signature before any part of the image arrives. With `--local`, `create` and `run` call it for every start from this image.

1. It turns the tag into a digest. A digest that's already in the cache gets the same check, because the cache only shows that content is whole.
2. It lists the signatures of that digest. More than 16 end the fetch, even if a good one is among them.
3. It reads each one, and skips those with a manifest over 4 MiB, a bundle over 1 MiB, or another image as their subject.
4. One signature has to pass every part of the check:

| Part | What has to be true |
| --- | --- |
| Digest | The signature covers the digest from step 1 |
| Kind | The signed statement is `https://sigstore.dev/cosign/sign/v1`, which `cosign sign` writes. Other statements about the same digest, such as a list of its software, don't count |
| Signer | The certificate names `afakt-workload-agents.yml` on `main` of `tbhb-dev/tbhbdev-private`, and GitHub Actions as the issuer |
| Certificate | The authority of `sigstore` issued it, and a public log of certificates has it |
| Time | The transparency log of `sigstore` has the signature, and a trusted time shows that the certificate was valid then |

If the registry or `sigstore` doesn't answer, the fetch fails with that reason, and not as a missing signature. A signature that the registry lists and no longer has gets an error of its own, because the image itself isn't missing.

**The signature shows who published an image, and not that it's the newest one.** Somebody with write access to the package can still move a tag back to an older image, whose signature stays good.

### Sign-in to a private registry

GitHub's registry refused a GitHub App token in a trial. The server can store a [classic GitHub token](../secrets/access.md#tokens-for-private-images) for the private image.

On macOS and Linux, the server has the route `POST /api/v1/image-pulls`, which downloads `ghcr.io/tbhb-dev/afakt-workload-agents`. Only a server on a Mac can store the token so far, so on Linux the route refuses every request with `image-token-missing`. Each request has only a tag or a digest, because the stored token and the folder of the cache come from the server:

1. Holding the cache's lock keeps the cleanup away during the download.
2. After the sign-in as `tbhb-agent` with that token, the server [checks who signed the image](#signature-of-the-private-image).
3. Only parts for this CPU type that aren't in the cache yet get downloaded.
4. The server cleans the cache down to its [size limit](#cache), unless somebody is using it, such as the `create` that asked for the pull. It remembers in memory which files the signed image has. If the cleanup fails, it logs `image cache not cleaned`, and the pull still works.
5. The answer is the digest that the signature covers. For a tag, that's the digest of the index for all CPU types, and not of the image for this Mac.

A digest whose signature fails the check also leaves the server's list, which has no reader yet.

The server's log says when the registry doesn't answer or a download is too slow, and what became of it. Each failure has a name, and never quotes the registry, an address, or the token:

| Error | Meaning |
| --- | --- |
| `image-not-found` | The registry has no such tag or digest |
| `image-token-refused` | The registry [refuses the token](../../faults/image-token-refused.md), or the account can't read the package |
| `image-not-signed` | The image has [no valid signature](../../faults/image-not-signed.md), more than 16 of them, or one that the registry lists and no longer has |
| `image-pull-failed` | Anything else, with a reason such as `the disk is full` |

For the sign-in and the download, these rules hold:

- **A sign-in needs the signature check,** and accepts only a user name and a password. A fetcher with a credential and no `Verify`, or with a refresh or access token, fails before any request. The fetch of a VM archive never calls `Verify`, and refuses a credential the same way.
- **Only the registry itself gets the credentials,** at its own host and port, and over HTTPS. If a response names another address for the sign-in, the fetch fails before it sends them. Storage behind a redirected download gets none.
- **Downloads use the proxy from the environment,** such as `HTTPS_PROXY`. That proxy passes the encrypted connection on, so it sees the name of the registry and not the credentials.

### A named worker gets the image from its server

`afakt-server-next` and `afakt-worker-next` work this way. The present `afakt worker` still reads the image [from its own cache only](../../faults/worker-image-missing.md).

**`create` checks the image first.** When `workload create` or `workload run` names this image, the server signs in with its token and reads the index, or the manifest and its configuration. It doesn't download a layer or check a signature, because it uses nothing from the image here. It refuses the workload if any of these holds, and the answer has the image's name and what to do:

- It has no usable token, or the registry refuses the token.
- The registry doesn't have the image.
- The image has no Linux build for the processor of any registered worker. The answer then lists the processors of the image and of the workers. Without a registered worker, the server takes the workload.
- The registry doesn't answer within 4 seconds, and the server's cache doesn't have the whole image for a worker's processor.

**The worker needs a certificate and the worker API's address.** The server serves the image's routes only on its worker API, over Transport Layer Security (TLS), and neither of its Unix sockets has them. It has a worker API only with both [`worker_api_origin` and `workload_api_origin`](../../../../manual/reference/commands/afakt/afakt.toml.5.md) set. The worker has to have [joined](identity.md) with a worker token. The pasted string of that token has the address, and the join gets the worker its certificate.

A named worker doesn't get the packages token, the registry's address, or a link to the registry. For its reserved or claimed instance, it asks its server over the [worker API](../../security/boundaries/supervisor-to-server.md), with its certificate:

1. It reads the preparation of its instance, with the image's digest.
2. It sends its CPU type to `POST /v1/workload-instances/{id}/image`. For that CPU type, the server pulls the image as above, with the signature check. Within seconds, the answer gives the count of bytes so far. The worker then asks again. Workers that want the same image share one pull, which goes on if one of them leaves. Stopping the server ends it.
3. Once the server has the image, the answer lists its files with their digests and sizes.
4. From `GET /v1/workload-instances/{id}/image/files/{digest}`, the worker gets each file that its cache lacks. It checks the manifest against the digest of step 1, and then each file against the manifest, whose size is also the limit. The list alone isn't proof. A file gets its name in the cache only when it's whole.
5. Last, it boots from its cache.

Only the worker with the instance's reservation or claim gets a file. Its image has to name that file, and the server must have pulled and checked the image since it started. Any other request with a good certificate gets the same answer as for a file that doesn't exist.

A transfer doesn't outlast the worker's right to it. The server reads no more of a file once the certificate of the request ends, or about a second after somebody removes the worker. The connection can still deliver bytes that the server had already sent to it, and the answer is then shorter than its declared length.

Both programs keep their cache in `cache/` in their data folder. If a worker shares the server's folder, it doesn't fetch anything.

When the server or the download can't provide the image, the worker refuses the instance with a reason, which `workload run` and `workload view` show. The instance [waits for another try](../../faults/worker-image-download-fails.md), unless the registry doesn't have the image.

## A project's own image

```dockerfile
FROM ghcr.io/tbhb-dev/afakt-base-ubuntu@sha256:…
RUN apt-get update && apt-get install -y postgresql-client
```

1. Projects keep a Dockerfile starting from a base image by digest.
2. Builds run inside a workload with the [Docker add-on](add-ons.md), or in project CI.
3. Results go to the server's registry, or to another one.
4. Refer to the image in the spec or with `--image`.

**An image that starts from one with agents has the agents in it too.** It belongs in a private registry, like its base. The build also needs the sign-in for that base. The token never enters the workload that builds: the host adds it to the requests to the registry, [as it does for other services](network-credentials.md#other-services) (proposed).

**An image that starts from something else works too** (proposed). afakt adds the run user, the certificates, and its own programs from outside. It only can't run an agent, unless the project installs one. If the tools of the image are in a folder such as `/nix`, an agent can't read them yet. [Container hardening](container-hardening.md) has that question.

**A build is the place for root.** An agent can't install packages with `apt-get`, because its root filesystem is read-only.

## From the registry to the container

| Step | Who | What happens |
| --- | --- | --- |
| 1 | Server | Turns the tag into the digest of the image's index, once, when it accepts the spec. It records that digest and the CPU types. With the [reservation](scheduling.md#a-pass-of-the-scheduler), it records the digest for the worker's CPU type. The worker only attaches disks for recorded digests |
| 2 | Worker | Looks for the finished disk in its cache |
| 3 | Worker | Downloads each part by digest, if the disk is missing. No command or worker gets a credential for private images. For afakt's private image, the server pulls with its stored token and checks the signature each time. The worker [gets those files from the server](#a-named-worker-gets-the-image-from-its-server). A part only gets its final name in the cache after the check |
| 4 | Worker | Has the layers unpacked into one file with the [Enhanced Read-Only File System (EROFS)](https://docs.kernel.org/filesystems/erofs.html) |
| 5 | Supervisor | Attaches the file to the virtual machine as a disk, before it boots |
| 6 | Guest agent | Mounts it. containerd uses it as the lower layer of the container's root |

- **A tag can't change a workload.** The server records the digest in `status.images`, and it [holds until somebody changes `image`](instances.md#spec-and-status). The next instance uses it, even if the tag has moved.
- **On `main`, one preparation fetches and checks the images** of steps 2 to 4, and the VM image. It runs at each start, after the workload's folder exists and before its supervisor runs, in `internal/adapter/outbound/vmprovider`. It takes the cache's lock, and it doesn't boot a virtual machine. A canceled start ends it. The check of the free disk space comes first.
- **Containers with the same image share the disk.** Workloads on one host can share it too, because nobody can write to it. [Virtual machines on Windows](windows-vmm.md) has the exception.
- **The virtual machine only boots when all its image disks are there.** A worker gets them [before it claims the workload](scheduling.md#from-the-reservation-to-the-start).
- **On a warm host, this saves about 7 seconds.** In a test on macOS, the first command ran after about 4.9 seconds with a finished disk, and after 11.5 to 13.3 seconds with a download in the guest.

### Unpacking

Somebody else made the archives with the layers. If the program that unpacks them has a bug, a hostile archive could take over the host. For that reason, a small virtual machine without a network does it (proposed). One of its disks has the layers, and `mkfs.erofs` writes the result to an empty second one. It boots from the current [VM image](vm-images.md). After each image, the worker destroys this machine.

This also works the same on each system. macOS and Windows have no `mkfs.erofs`.

The program keeps owners, permissions, and links. The image's settings, such as `Env`, `User`, `Entrypoint`, and `Cmd`, aren't files. The host reads them from the image's configuration, and [sends what's needed](container-init.md) to the guest.

### Cache

Each worker has a cache in a folder. It isn't a registry. Only the worker writes to it, no other program serves its files, and guests can't reach it. A virtual machine receives only a disk from it. Entries use digests or keys as names, and never change.

| Path in the cache (proposed) | Contents | Key | Used by |
| --- | --- | --- | --- |
| `blobs/` | Downloaded layers and other parts | Their digest | Unpacking |
| `snapshots/` | Finished disks for images | The digest of all layers in order, with the CPU type | Virtual machines |
| `toolchains/` | Toolchain snapshots | The toolchain, the project's lock file, the CPU type, and the C library | [Image volumes](container-filesystem.md#image-volumes) |
| `workspaces/` | [Workspace images](../workspaces/contents.md#workspace-images) | The digest | Virtual machines |
| `workspace-disks/` | [Stored copies](storage.md#stored-copies) of the disks of workloads, encrypted | The workload and `disksVersion` | The next instance |
| `guest/`, `templates/` | [VM images](vm-images.md#cache) and empty disks | The digest, or the size | Virtual machines |

- **The limit is 50 GB,** a constant in afakt. The cleanup runs after `create` or `run` made the new workload's disks, and after each successful pull of the private image by the server. Over the limit, what nobody used for the longest time goes first. Each use sets a file's modification time, because a system may not update the access time.
- **Disks in active use always stay.** The cache keeps both a workload's image disk and its VM image for as long as its supervisor runs. The file `cache-uses` in the workload's folder names them. A file under `workload-folders/` in the cache stores the absolute path to that folder. Once the supervisor has ended, the workload is `lost` and no longer keeps any cache entry from removal.
- **Cleanup and downloads take the same lock,** so one can't delete what the other is about to use. Fetches share it, and the cleanup doesn't run while anyone holds it. Downloaded parts go by age, as finished disks do. A partial download that nobody is writing goes after a day, or earlier when the cache is over its limit (proposed).
- **Only complete image disks get their cache names.** Each build uses its own temporary folder. If Windows refuses to replace another build's read-only disk, the second build uses the disk already there.
- **A toolchain snapshot only goes to containers with the same C library,** because compiled packages for `glibc` don't work with `musl`.
- **Workers fetch in advance** (proposed) when the server switches to another VM image or somebody publishes an image, and when a project's lock file changes. That happens in the background and never holds up another launch. The record of a launch says whether everything was there.

### Downloads that remain in the guest

| Download | Where it goes |
| --- | --- |
| `docker pull` in a workload with the Docker add-on | Through the workload's own network, with its [policies](network-policies.md). afakt doesn't cache it |
| The toolbox for [`afakt workload debug`](command-execution.md) | It doesn't need a download. Its disk comes with the VM images, and the host attaches it at each boot, on every system (proposed). It's read-only and takes no memory until somebody uses it |
| `debug --image REF` with another image | The worker downloads and unpacks it first, with the same checks of the digest. Then the supervisor attaches the disk to the running machine. On macOS, that goes over USB and takes over a second. It's the only disk there that arrives after the boot |

## Certificates

To add a credential to a request, the host [ends the encryption itself](network-credentials.md). Programs in the container then see a certificate from the workload's own certificate authority. Without that authority in the program's trust list, connections fail.

**Each boot of a workload creates a fresh authority.** The supervisor generates it and keeps the key in memory only. [Workload identity](identity.md) describes it. The host sends the public certificate in [`container.create`](vm-control-api.md#containers), and not in the boot files. Images never embed it, because each boot uses a different authority.

Different programs check different certificate paths. Before a container starts, the guest agent prepares each location:

| Place | What the guest agent does | For |
| --- | --- | --- |
| The guest's own list | Adds the certificate at boot | containerd, Docker, and Git in the guest |
| The image's list, `/etc/ssl/certs/ca-certificates.crt` in both base images | Makes a file with the image's certificates and the new one, and mounts it over the original, read-only | Most programs. On Alpine, `/etc/ssl/cert.pem` is a link to it |
| `/.afakt/ca/afakt.pem` | The certificate by itself, for the variables in the next table | Programs with a list of their own |
| `~/.pki/nssdb` | Creates the database without a password, and adds the certificate with the trust `C,,`. That has to happen before a browser starts, or the browser prompts for a password | Chromium, which ignores the list of the system |
| A copy of Java's `cacerts` | Adds the certificate, if the image has Java. `JAVA_TOOL_OPTIONS` points to the copy, with `-Djavax.net.ssl.trustStore` | Java. Nobody has tested it in a guest yet |

Before it creates the container, the guest writes `/.afakt/ca/afakt.pem` into memory, which [each boot fills again](kept-files.md#files-that-a-boot-takes-fresh). The container has that folder read-only. As the other files are in memory too, in the guest's `/run/afakt/ca`, the image itself doesn't change. Chromium's database is the exception. It's in the home folder, which the next instance keeps, while its boot has another authority. For that reason, the guest agent replaces the certificate there at each boot (proposed). If an image has no list, it gets a new file at the usual path.

The guest agent sets these variables for each task:

| Variable | Read by |
| --- | --- |
| `SSL_CERT_FILE` | OpenSSL, Go, `gh`, Codex |
| `NODE_EXTRA_CA_CERTS` | Node.js, npm, Claude Code |
| `GIT_SSL_CAINFO` | Git |
| `CURL_CA_BUNDLE` | curl |
| `PIP_CERT`, `REQUESTS_CA_BUNDLE` | pip, and Python programs with `requests` |
| `UV_NATIVE_TLS=true` | uv |
| `CARGO_HTTP_CAINFO` | Cargo |
| `CLOUDSDK_CORE_CUSTOM_CA_CERTS_FILE` | `gcloud`, which has a list of its own and only reads this setting |
| `AWS_CA_BUNDLE` | The command-line client of Amazon Web Services |

`NODE_EXTRA_CA_CERTS` has the file with the one certificate, because Node.js adds it to its own. The others have the full list, because these programs use it instead of theirs.

- **A variable in the spec comes later** and replaces afakt's. Whoever sets `SSL_CERT_FILE` has to include the certificate.
- **No program gets an option that turns the check off.** Such a setting would accept any certificate.
- **A test checks both directions.** For each new base image, every tool in the table connects to a server with a certificate of the authority. That has to work, and the test compares the answer. It then connects to one with an unknown certificate, which has to fail.
- **The guest agent doesn't use this list for its own connection to the host.** It accepts the one certificate from its boot files. See [Workload identity](identity.md#from-the-guest-to-the-host).
- **Programs with a fixed certificate** can't work through such a connection. For their destinations, the host passes the encrypted connection on without looking into it.

## When something fails

| Situation | Result |
| --- | --- |
| The registry has no such image, or no build for the CPU type | `create` fails with the reference |
| The registry refuses the sign-in, or the server has no usable token | `create` fails, and the message has the image and what to do. The private image doesn't start, also when it's in the cache |
| The registry doesn't answer | `create` fails if the server can't look up the digest. Later, the worker uses its cache, if it has the digest. If not, [another worker](scheduling.md#a-worker-that-cant-take-a-workload) gets the workload. For the private image, `create` fails in both cases, as it does when the server doesn't run |
| A part doesn't match its digest | The worker deletes it and downloads it once more. After that, the start fails |
| Unpacking fails, or takes too long | The start fails. The small virtual machine is gone, and nothing gets into the cache |
| The harness isn't in the image | The server refuses to create the task or conversation, and names the harness |
| The disk isn't in the guest | `image_not_attached` from `container.create`. This is a bug in afakt |
| A program doesn't trust the host's certificate | An error such as `unable to get local issuer certificate`. The program has its own list, and needs a setting of its own |

## In the first iteration

| Topic | Now |
| --- | --- |
| Base images | The images of Ubuntu and Alpine by digest, with the `af` command on top. CI publishes them as `afakt-base-ubuntu` and `afakt-base-alpine` on GitHub's registry, `ghcr.io` |
| Agents, sign-in | `images/workload-agents` builds `buildpack-deps` for Ubuntu 26.04 with Claude Code, Codex, `agy`, `mise`, and `af`, and sets `agy`'s placeholder sign-in, onboarding, and trusted-workspace files under `/home/ubuntu/.gemini/antigravity-cli/`. CI here tests it, and a private repository builds and publishes it. This repository is public, and a package that its workflows create [is public too](#private-packages). Only the server signs in to a registry, for the private image. Other images have to be public |
| Local workloads | Alpine by default. `--image` takes another public image, or the private one through the server |
| Path into the guest | The host makes a read-only EROFS disk from the image and attaches it. The guest lays the scratch disk over it, and starts the container there |
| Unpacking | On the host, once for each image, into a disk in the cache. [`imagedisk`](../../../../../../../../internal/adapter/outbound/imagedisk/image.go) does that in the process that creates the workload, and not in a virtual machine. The contents of files wait in an unnamed file beside the disk |
| Layers, toolchain snapshots | None |
| Certificates | Only the ones of the image. The guest can write `/.afakt/ca/afakt.pem`, but the host doesn't send a certificate or end encryption yet |

[How local workloads work](../../../../manual/explanation/workloads/index.md) describes the path of the image today.

## Open questions

- **Do afakt's base images also exist without agents?** The recommendation is yes, as the public ones of today. A database or a test doesn't need an agent, and nobody has to sign in for them. The agents layer takes the private one by default, and every other workload gets the public one (proposed).
- **Are images allowed that don't start from afakt's, and how does an agent run in one?** The recommendation is to allow them, because everything that afakt needs comes from outside the image. Without a harness in the image, the server refuses to create the task or conversation for now. Later, afakt could attach a disk with the harness and mount it for each launch. That would also bring a new version without a new image.
- **Where does afakt unpack layers?** The recommendation is a small virtual machine on each worker. containerd in the guest can also [do it](https://github.com/containerd/containerd/blob/fcd43222d6b07379a4be9786bda52438f0dd16a1/docs/snapshotters/erofs.md). The project calls that experimental, and the guest would have to download the image. CI could do it for afakt's own images, but not for the ones of others. A program on the host is the simplest, and today's package works that way: it's Go code that never writes a file of the image to the host's file system. A bug in it would still be a bug in a process with the worker's rights, so it needs a sandbox like the proxy's at least.
- **Which images does `debug --image` accept?** The recommendation is any image that a container could use, with a message that it takes longer. A list of finished ones would be faster, and too strict for an emergency.
- **Do the certificate settings work with today's versions?** The tests ran on Alpine, and used older versions of the harnesses. Claude Code was still a Node.js program there, and is a program of its own now. The tests have to run again on both base images. For uv, two settings were on together, and newer versions may use the name `UV_TLS_CA_STORE`.

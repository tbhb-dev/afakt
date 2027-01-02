---
type: RFC Page
title: Deployment, secrets, and dependencies
description: Where afakt-gateway runs on each platform, how secrets and tunnels stay isolated, and `Bento` license, upkeep, and footprint data.
x-afakt-id: 01mba171m0fp2vnrc68tnjstx6
x-afakt-relations: {part-of: [index.md]}
generated:
  by: antigravity/gemini-4-neon-high
  at: "2027-01-02T01:50:00Z"
tags: [afakt, events, github, architecture]
sidebar: {label: Deployment and security, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Deployment, secrets, and dependencies

## Runtime placement and lifecycle

`afakt-gateway` runs as its own process everywhere, matching [Building block view](../../engineering/architecture/05-building-block-view.md#names-of-long-running-programs). Embedding `Bento` inside `afakt-server` would keep hostile HTTP intake inside the server's trust boundary and drop webhooks whenever `afakt-server` restarts.

| Platform | Service and watcher | NATS path |
| --- | --- | --- |
| Linux | `systemd` unit `afakt-gateway`, watched by `afakt-watchdog` | External NATS over Transport Layer Security (TLS) with credentials, or opt-in loopback port |
| macOS | Signed, notarized binary under `launchd` (`dev.afakt.gateway`), watched by `afakt-watchdog` | Opt-in authenticated loopback port on embedded NATS |
| Windows | Windows service `afakt-gateway` (`afakt-gateway.exe`) | Opt-in authenticated loopback port or external NATS |
| Kubernetes | Separate `Deployment` (2+ replicas) with `/healthz` probes | External NATS cluster over TLS with credentials |

`afaktup` and `afakt self-update` update Linux, macOS, and Windows binaries in the same signed release as `afakt-server`. Helm and Argo CD update the Kubernetes Deployment by digest. A separate Deployment lets `afakt-gateway` run two or more replicas and stay up during `afakt-server`'s `Recreate` updates ([RFC 0004](../0004-server-on-kubernetes/chart.md)).

On `main`, `internal/platform/events/nats/bus.go` starts embedded NATS with `DontListen = true`. To keep one gateway model in embedded mode, `afakt-server` opens a loopback-only NATS port only when configured for a local gateway, requiring a publish-only credential for `afakt.external.>`. Remote NATS connections still require TLS and credentials (`nats-connection-protected`).

## Secrets, tunnel, and compromise scope

**Webhook secret storage.** Keeping the webhook secret outside afakt's main secret store means `afakt-gateway` never accesses PostgreSQL, the secret encryption key, or `server.sock`. `afakt-gateway` loads one or two secrets (active plus previous for rotation) from a file at startup or on `SIGHUP`. It enforces at least 32 bytes and masks all values.

- **Kubernetes.** Mounted Secret (`defaultMode: 0440`, `runAsNonRoot: true`).
- **Linux.** `systemd-creds` encrypted credential (`LoadCredentialEncrypted`), as in [Secret store](../../engineering/architecture/secrets/stores.md#linux-server).
- **macOS and Windows.** Owner-only file (`0600` on macOS, restricted access control list on Windows) outside config files.

**Tunnel and proxy rules.** On macOS, a local Cloudflare tunnel (and on Linux or Kubernetes, a proxy or Gateway `HTTPRoute`) forwards only `POST /webhooks/github` to `afakt-gateway`, never to `afakt-server`, `server.sock`, or Temporal ([R18](../../engineering/security/threats/proxy-past-the-receiver.md)). Operators turn off body logging at the edge, run the tunnel under its own OS user, and allowlist GitHub's IP ranges where supported.

**Compromise scope.** An attacker who controls `afakt-gateway` gets only the webhook secrets and a publish-only NATS credential on `afakt.external.>`. They can't read `AFAKT_EVENTS`, `AFAKT_CONTENT`, transcripts, model credentials, or database records, and can't start workloads. At worst, the attacker forges hints up to the stream's 64 MiB cap, bounded downstream by the integration service's GitHub API share.

## License, dependencies, upkeep, and footprint

Facts verified from `github.com/warpstreamlabs/bento` `v1.23.0` (`sum.golang.org`, commit `9d736e455a13446d575cc32e575a9e78d0b03b6f`):

- **License.** [MIT](https://github.com/warpstreamlabs/bento/blob/9d736e455a13446d575cc32e575a9e78d0b03b6f/LICENSE). Scanning all 82 non-stdlib modules in `afakt-gateway` finds 39 `MIT`, 21 `Apache-2.0`, 20 `BSD`, and 2 unmodified `MPL-2.0` (`golang-lru/v2`, `golang-lru/arc/v2`), all allowed by `dependencies-013`.
- **Upkeep and security.** WarpStream Labs (part of Confluent) maintains tagged releases ([CHANGELOG.md](https://github.com/warpstreamlabs/bento/blob/9d736e455a13446d575cc32e575a9e78d0b03b6f/CHANGELOG.md)), CI test and vulnerability jobs ([test.yml](https://github.com/warpstreamlabs/bento/blob/9d736e455a13446d575cc32e575a9e78d0b03b6f/.github/workflows/test.yml), [govulncheck.yml](https://github.com/warpstreamlabs/bento/blob/9d736e455a13446d575cc32e575a9e78d0b03b6f/.github/workflows/govulncheck.yml)), and private reporting ([SECURITY.md](https://github.com/warpstreamlabs/bento/blob/9d736e455a13446d575cc32e575a9e78d0b03b6f/SECURITY.md)). Web search didn't find open OSV or GHSA advisories on `warpstreamlabs/bento`. `dependencies-014` still needs an OSV lockfile scan on the build PR, and `dependencies-012` needs a 1,000-star Go dependent or waiver because upstream distributes via Homebrew and containers rather than Debian, Ubuntu, Fedora, or Alpine.

| Build (macOS arm64, Go 1.27.5) | Binary (symbols / stripped) | Modules / packages | Idle / burst memory |
| --- | --- | --- | --- |
| Stock `components/all` | 328 MiB / 229 MiB | 392 / 3,507 | Untried |
| Minimal `pure` + `io` + `nats` | 41 MiB / 28 MiB | 97 / 561 | 39.2 / 73.4 MiB |
| Proposed `afakt-gateway` (`pure` + `nats` + Go guard) | 36 MiB / 25 MiB | 82 (37 net-new) / 258 non-stdlib (660,577 lines) | 36.1 / 38.1 MiB |

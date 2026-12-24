---
type: Standard
id: dependencies
practice: software-development
title: Dependencies standard
description: What a third-party dependency has to meet before afakt uses it, and how to add, pin, update, and scan it.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code:2.1.330
    model: anthropic:claude-opus-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:d023a33c4b3acacd
    at: "2026-12-23T21:56:51Z"
---

# Dependencies standard

## Purpose

Use this standard to choose a third-party dependency, and to make sure that each one is reproducible, reviewed, and scanned in any language. Stable rule IDs (`dependencies-NNN`) let reviews, build briefs, and checks cite the same obligation as wording evolves.

## Scope

This standard applies to every package manager, toolchain pin, GitHub Actions reference, and container image in this repository. Language standards add rules for their own ecosystem, such as the [Go standard](../../../../../rules/engineering/go.yaml) for `go.mod` and `go.sum`.

The rules for choosing have two levels of strictness:

- **Everything applies** to a dependency that ships in a program, a guest image, or the published site, and to a tool that runs with secrets, such as the one that signs releases.
- **A tool that only builds or tests** has to meet `dependencies-011`, `dependencies-014`, `dependencies-017`, and `dependencies-018`. It may miss the other rules from `dependencies-009` to `dependencies-021` without an exception, because afakt can replace it without changing what ships.

Code that handles secrets, cryptography, or hostile input needs more: well-known users alone don't meet `dependencies-009` there. Hostile input is anything that a workload, an image, or a stranger on the network can shape.

The rules follow the life of a dependency:

- **Choose it:** `dependencies-009` to `dependencies-018` say what it has to meet.
- **Add it:** `dependencies-005`, `dependencies-019` to `dependencies-021`, and `dependencies-006` say what the pull request shows and where the code goes.
- **Keep it:** `dependencies-001` to `dependencies-004`, `dependencies-007`, `dependencies-008`, and `dependencies-022` cover pins, updates, scans, and a second look.

Look at the standard library first. If it already has the hard part, it counts as the library, as with Go's `crypto/hmac`: it checks a signature, and the few lines around it don't need a dependency.

A good library for one operating system is welcome. That system's driver uses it, and the other systems use something else.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `dependencies-009` | `must` | Take a dependency only if two people each made at least 5 commits in the last 12 months, a company or foundation maintains it, or two well-known projects with different owners depend on it. | One person can stop. A second maintainer, an organization, or a large user can continue the work on the code. [OpenSSF](https://github.com/ossf/wg-best-practices-os-developers/blob/43f443af0ce43212ea37ce9b365060bc498def5a/docs/Concise-Guide-for-Evaluating-Open-Source-Software.md) asks for more than one maintainer, and [Russ Cox](https://research.swtch.com/deps) counts wide use as a hedge. | Pull request review |
| `dependencies-010` | `must` | Take a dependency only if its project had a commit or a release in the last 12 months, or if the pull request shows that the code is small and finished. | Nobody fixes an abandoned project. [Scorecard](https://github.com/ossf/scorecard/blob/c138c5e688a98b67da39a3bbd54c3289513d4f95/docs/checks.md#maintained) notes that a small utility may not need any maintenance. | Pull request review |
| `dependencies-011` | `must` | Don't take a fork while the original project is alive, unless an organization maintains the fork as a project of its own. | A personal fork can miss the original's fixes and reviews. [OpenSSF](https://github.com/ossf/wg-best-practices-os-developers/blob/43f443af0ce43212ea37ce9b365060bc498def5a/docs/Concise-Guide-for-Evaluating-Open-Source-Software.md) warns against one. | Pull request review |
| `dependencies-012` | `must` | Name in the pull request a well-known project that depends on it. | Other users find faults first. | Pull request review |
| `dependencies-013` | `must` | Ship only code under Apache-2.0, a license on the [CNCF list](https://github.com/cncf/foundation/blob/92d14b725f0c0b7812ccc31c691bf158036593d7/policies-guidance/allowed-third-party-license-policy.md#approved-licenses-for-allowlist), MPL-2.0 if afakt doesn't change the code, or OFL-1.1 for a font. This includes the packages that a dependency brings along. | These licenses let afakt publish the programs and still license its own code under Apache-2.0. | Pull request review |
| `dependencies-014` | `must` | Take a version with no known open vulnerability in the code that afakt uses. | Attackers read the [advisories](https://osv.dev/) too. | Pull request review, with the version looked up in OSV |
| `dependencies-015` | `must` | Let a dependency handle secrets, cryptography, or hostile input only if its project says how to report a vulnerability. | Without a [security policy](https://github.com/ossf/scorecard/blob/c138c5e688a98b67da39a3bbd54c3289513d4f95/docs/checks.md#security-policy), a finder has to publish the flaw or keep quiet. | Pull request review |
| `dependencies-016` | `must` | Take code only from a project that runs its tests in continuous integration. | [Tests on each change](https://github.com/ossf/scorecard/blob/c138c5e688a98b67da39a3bbd54c3289513d4f95/docs/checks.md#ci-tests) catch a fault before a release brings it to afakt. | Pull request review |
| `dependencies-017` | `must` | Take a tagged release, unless the pull request explains why only a commit works. | A release is a point that its makers chose. It has notes and a number that scanners know. | Pull request review |
| `dependencies-018` | `must` | Don't add a second library for a job that one in the same language does already. | Each library needs its own updates, scans, and knowledge. | Pull request review |
| `dependencies-005` | `must` | Explain in the pull request why the change adds a dependency and why the standard library or an existing dependency doesn't serve. | A reviewer weighs each new dependency's cost against its benefit. | Pull request review |
| `dependencies-019` | `must` | For secrets, cryptography, or hostile input, read the source of what afakt calls at the version that it takes, and say in the pull request what it showed. | Documentation leaves out the surprises. [Russ Cox](https://research.swtch.com/deps) advises reading some of the code. | Pull request review |
| `dependencies-020` | `must` | State in the pull request how many packages and lines the dependency brings along, beside the lines of afakt's own code that it replaces. | A large library in place of a few lines costs more to review and update than it saves. [Chromium](https://chromium.googlesource.com/chromium/src/+/010c81f6209fb247ac6cc57e9e47d495539331aa/docs/adding_to_third_party.md) asks for the weight too. | Pull request review |
| `dependencies-021` | `must` | Import a dependency only where the import rules list it: in the adapter or driver that wraps it, or in the code written in it if it's a framework, such as Cobra or React. | A replacement then changes one place. | `go_arch_lint_test` for Go and pull request review for other languages |
| `dependencies-006` | `must` | When adding a dependency, leave the ceilings in the package's `BUILD.bazel` file for test reach, size, and complexity unchanged and trim imports instead. | A dependency can't widen what a package pulls in without review. | Pull request review |
| `dependencies-001` | `must` | Commit a lock file beside each manifest, and change the two together. | A build resolves the same versions on every host. | `go_mod_tidy_test` for Go modules and pull request review for other lock files |
| `dependencies-002` | `must` | Pin a GitHub Actions reference to a full commit hash with a version comment, and pin a container image by digest. | A moved tag or image can't change what a build runs. | `zizmor_test` (unpinned uses) and pull request review for images |
| `dependencies-003` | `must` | Wait 5 days after a third-party release before Renovate proposes a major, minor, patch, or digest update. | Maintainers and scanners withdraw a compromised release within that window. | `renovate_grouping_test` and `lock_cooldown_test` (the Python lock) |
| `dependencies-004` | `must` | Open security updates at once, without the cooldown. Group Go module security updates and npm security updates by ecosystem, and open other security updates in individual pull requests. | A known vulnerability gets its fix without a wait. | `renovate_grouping_test` (`test_security_updates_skip_cooldown`) |
| `dependencies-007` | `must` | Scan each ecosystem's locked closure for known vulnerabilities in a Bazel test. | A vulnerable version fails a check before it merges. | `govulncheck_test` and `pip_audit_test` |
| `dependencies-008` | `must` | Give each held update a comment that states the planned migration and when to lift the hold. | A reader can tell when a hold has no reason left. | Pull request review |
| `dependencies-022` | `must` | Check a dependency against this page again when its project is archived, changes owner, ends the release line that afakt uses, or goes a year without a release. | A good choice can turn bad while afakt's code stays the same. | Pull request review of each update |

**Retired IDs (never reused):** none.

## How it's checked

Reviewers check each dependency change against this page. The author puts the evidence for each rule in the pull request, with the date of the look. `go_mod_tidy_test` fails when the Go lock file is stale, and `govulncheck_test` and `pip_audit_test` fail on a known vulnerability. `go_mod_scan_test` fails on a retracted, deprecated, or malicious module. Look each version up in [OSV](https://osv.dev/). The [known vulnerabilities standard](../../../../../rules/engineering/vulnerabilities.yaml) sets how fast to fix what a scan finds. The Renovate preset tests fail when the cooldown or the security bypass changes. Review alone covers the other rules. For `dependencies-022`, nothing watches a project between two updates. `renovate_holds_test` adds a partial check for `dependencies-008`: it fails when either current hold disappears.

### What counts as evidence

- **Maintainers, for `dependencies-009`:** count the people with at least 5 commits on the default branch. Leave out bots and merge commits. An organization counts only if the project's own pages say which company or foundation is behind it. A GitHub organization alone doesn't count.
- **A well-known project, for `dependencies-009` and `dependencies-012`:** link to the file where it declares the dependency, in the same major version. It has another owner, and at least 1,000 stars on GitHub. A package in Debian, Ubuntu, Fedora, or Alpine also counts.
- **A way to report a vulnerability, for `dependencies-015`:** link to a private one. That's a `SECURITY.md` of the project or its organization, GitHub's private reporting, or a security address on the project's site. A public issue tracker doesn't count.
- **The weight, for `dependencies-020`:** give the number of new packages in the lock file, and of their source lines. Tests and comments don't count. For a program, an image, or a GitHub Action, the installed size takes the place of the lines.

## Exceptions

These dependencies miss a rule, and stay for the reason given.

- `dependencies-009` and `dependencies-012`: `diff2html` in the diff viewer, and `@headless-tree/core` and `@headless-tree/react` in the file tree. One person makes most of the changes to each, and the check didn't find a well-known user. Each serves one component, which could take another library.
- `dependencies-009`: `astro-expressive-code` in the docs site. One person makes most of the changes. Starlight brings the package along in any case.
- `dependencies-009`: `github.com/Code-Hex/vz` for virtual machines on macOS. One person maintains it. It's a thin layer over Apple's Virtualization framework.
- `dependencies-009`: `github.com/mdlayher/vsock` for the socket between a virtual machine and its host. One person maintains it. It's small, and `golang.org/x/sys` has the calls that could replace it.
- `dependencies-013`: `elkjs` in the design system, under EPL-2.0 or GPL-3.0. afakt uses it unchanged, to lay out one example diagram and the overview of lines.
- `dependencies-015`: `github.com/erofs/go-erofs` in the image disk adapter. The adapter uses only the part that writes a disk, and containerd depends on the project.
- `dependencies-015`: `codeberg.org/miekg/dns` in the guest's DNS server. The server runs inside the workload's own machine.
- `dependencies-017`: `go.uber.org/nilaway`, a lint tool, and the schemas of `SchemaStore/schemastore`, which check configuration files. Both projects publish commits only.

## Related

- [Standard for writing standards](../../../../../rules/engineering/standards.yaml)
- [Known vulnerabilities standard](../../../../../rules/engineering/vulnerabilities.yaml)
- [Security standard](../../../../../rules/engineering/security.yaml)
- [Go standard](../../../../../rules/engineering/go.yaml)
- [Go boundaries standard](../../../../../rules/engineering/go/boundaries.yaml)
- [Go security standard](../../../../../rules/engineering/go/security.yaml)
- [Repository instructions](../../../../../../../AGENTS.md)

---
type: Architecture
title: Workload templates
description: Named resources with versions that fill in part of a workload spec, and how their fields combine with those of the caller.
x-afakt-id: 01mb13taa2e2y94tzw7ke5zwzf
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:38:37Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Templates, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload templates

A **template** is a separate resource that fills in part of a spec. It belongs to a project or to the whole server, and has a name and versions. Publishing a version makes it final.

- **Fields.** They're the same as in a spec, and a template can leave out any of them.
- **Order.** The template's fields come first, then those of the caller's file, and then the flags. A list from the caller replaces the whole list of the template. afakt doesn't merge lists by name.
- **Worker selectors add up,** because each is a condition. If a template and a caller have different values for the same label, afakt refuses the spec.
- **Record.** The workload stores the filled-in spec, with the name, version, and digest of the template beside it. The settings that the server worked out, for security and add-ons, are there too. A new version doesn't change existing workloads.
- **Policy.** The policy check reads the filled-in spec, so a template can't get around a rule.
- **Home folder.** A template's paths start with `~/` because it doesn't know the user of the image.

A template is the right place for what a kind of project always needs. One for Bazel puts a scratch volume at `~/.cache/bazel`, and one for projects with Docker lists the add-on.

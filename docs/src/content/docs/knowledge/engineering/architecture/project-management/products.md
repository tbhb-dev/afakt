---
type: Architecture
title: Products
description: What a project makes and keeps, such as an app or a library. Covers what belongs to a product, with its systems and its knowledge base.
x-afakt-id: 01maypjcm0ecg88eh6eb9hw7k8
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:20:00Z"
tags: [afakt, project-management, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Products

A **product** is something that a [project](index.md) makes and then keeps over time, such as an app, a service, or a library. afakt is one, and it builds others.

This page is a proposal, except for the [settled points](../work-management/index.md#settled-points).

## Parts of a product

| Part | Meaning | Number |
| --- | --- | --- |
| Name | What people call it | 1 |
| Description | What it's for, and who uses it | 1 |
| Project | The one that it belongs to | 1 |
| Repositories | Where its code is. A repository can have the code of two or more products | Any |
| [Knowledge base](#knowledge-bases) | The files with its needs and requirements, among others | 0 or 1 |
| [Systems](../work-management/requirements.md#systems) | How it's built. They come from the knowledge base | Any |
| [Work items](../work-management/work-items.md) | The work on it | Any |
| [Release settings](../release-management/index.md#settings-of-a-product) | When, how, and where it comes out | 5 |
| [Releases](../release-management/releases.md) | Its versions | Any |
| [Environments](../change-management/environments.md#environments) | Where it runs | Any |
| [Incidents](../incident-management/incidents.md) and [problems](../problem-management/problems.md) | When it failed its users, and why | Any |

**The record is in afakt and not in a repository.** A new product starts with a name and a description. Its repository and its knowledge base follow from the first work items.

**Systems are how the product works inside.** They can all change, and it's still the same product. Even the system at the top of the inventory doesn't stand for the product.

## Knowledge bases

A **knowledge base** says what a product is and what it has to do. It has the product's needs, constraints, requirements, systems, faults, and alarms, and pages such as its architecture. These are files in a repository, so they change through [pulls](../work-management/pulls.md).

**Each product has its own.** You're reading the one of afakt. The model has the kinds of records and their links. It never depends on a system or a requirement of afakt's.

**It's in one folder of one repository,** even if the code is in two. If a repository has two products, each one has its own folder.

**A link to one of these records has its repository and its ID.** It still works after somebody changes the title or moves the file.

## Open questions

1. **Which states does a product have?** It could be an idea or already retired, for example. The proposal is to wait until something depends on the state.
2. **Can a product be a part of another one?** The proposal says no, because systems already have parts. A library with users of its own is a product, and other products depend on it.

## Later

More can belong to a product as the model grows, such as health and a roadmap.

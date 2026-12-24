---
type: Standard
id: relations
practice: software-development
title: Page and record relations
description: How to express typed links in document metadata.
status: active
owner: tools
updated: "2026-12-24"
---

# Page and record relations

## Purpose

Tools can find related documents and check that their links make sense.

## Scope

Markdown pages and YAML records in the knowledge base.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `relations-001` | `must` | Declare a named relation once, on the document that refers to its target. | Tools can derive the reverse relationship. | `//docs:cue_test` and pull request review |

Use `x-afakt-relations` with a list of distinct targets under each relation name.

```yaml
x-afakt-relations:
  part-of: [.]
  derived-from: [../../rfcs/0001-example/index.md]
```

Resolve file targets relative to the referring file. The shorthand `.` selects its directory's `index.md`, `..` selects the parent's, and `../..` selects the grandparent's. Specify the file explicitly for other directories.

Use an external HTTPS URL only when the relation permits URL targets. Refer to repository pages by path.

Choose the direction from the source type in the table. A procedure refers to its process, and a control refers to the threat it mitigates. Describe details of individual links in the body. A retired document may refer to its replacement. For security pages, the terminal status is `deprecated`.

On a trust boundary, `goes-from` names the side that opens the connection, and `goes-to` names the side that the connection goes to. The data can move in either direction. For example, a command goes from the user's account to the registry, although the images come back.

A requirement with parts is met when all its parts are met. Use `derived-from` to identify why a document exists. Use `sources` for material the author consulted, `x-afakt-code` and `x-afakt-tests` for code and evidence, and ordinary Markdown links for references in prose.

## How it's checked

CUE validates the names and target formats. The following registry identifies the source and target types of each relation. A relation may limit a source to one target.

| Relation | Meaning | Reverse label | Source | Target | One target |
| --- | --- | --- | --- | --- | --- |
| `part-of` | is part of | Contains | Procedure | Process | Yes |
| `part-of` | is part of | Contains | Guide | Process | Yes |
| `part-of` | is part of | Contains | System | System | Yes |
| `part-of` | is part of | Contains | Requirement | Requirement | No |
| `part-of` | is part of | Contains | RFC Page | RFC | Yes |
| `depends-on` | needs | Needed by | RFC | RFC, URL | No |
| `depends-on` | needs | Needed by | Requirement | Requirement, Security Assumption, URL | No |
| `explained-by` | is explained by | Explains | Rules | Guide, URL | No |
| `see-also` | is related to | Related to | Rules | Rules, URL | No |
| `derived-from` | comes from | Led to | Requirement | Need, Constraint, Requirement, Threat, Host Guarantee, RFC, URL | No |
| `derived-from` | comes from | Led to | Architecture | RFC, URL | No |
| `derived-from` | comes from | Led to | Term | RFC, URL | No |
| `derived-from` | comes from | Led to | Process | RFC, URL | No |
| `derived-from` | comes from | Led to | Procedure | RFC, URL | No |
| `derived-from` | comes from | Led to | Rules | RFC, URL | No |
| `derived-from` | comes from | Led to | Guide | RFC, URL | No |
| `superseded-by` | is replaced by | Replaces | Any | Same type | No |
| `will-replace` | will replace | To be replaced by | Architecture | Architecture | Yes |
| `alias-of` | is another name for | Also called | Term Alias | Term | Yes |
| `distinct-from` | isn't the same as | Isn't the same as | Term | Term | No |
| `can-cause` | can cause | Can be caused by | Fault | Fault | No |
| `can-break` | can break | Can be broken by | Fault | Requirement | No |
| `detects` | goes off for | Detected by | Alarm | Fault | No |
| `handled-by` | is handled by | Handles | Alarm | Procedure | No |
| `handled-by` | is handled by | Handles | Fault | System | Yes |
| `suppressed-by` | is hidden while this is active: | Hides | Alarm | Alarm | No |
| `mitigates` | makes less likely or less harmful | Mitigated by | Security Control | Threat, URL | No |
| `satisfies` | makes true | Satisfied by | Security Control | Host Guarantee, URL | No |
| `protected-by` | is protected by | Protects | Asset | Security Control | No |
| `protected-by` | is protected by | Protects | Trust Boundary | Security Control | No |
| `carried-out-by` | is carried out by | Can carry out | Threat | Threat Actor | No |
| `crosses` | crosses | Crossed by | Asset | Trust Boundary | No |
| `relied-on-by` | is relied on by | Relies on | Security Assumption | Trust Boundary | No |
| `goes-from` | goes from | Starts here | Trust Boundary | Trust Zone | Yes |
| `goes-to` | goes to | Ends here | Trust Boundary | Trust Zone | Yes |

## Exceptions

A type may require a relation or restrict targets further. Controls must name at least one local threat. A former name of a term is a retired term alias, and `alias-of` names the current term.

## Related

- [Frontmatter reference](frontmatter.md)

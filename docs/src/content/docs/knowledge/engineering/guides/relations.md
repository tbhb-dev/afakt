---
type: Guide
title: Page and record relations
description: How to express typed links in document metadata.
x-afakt-id: 01mamewh9resjrkzv1snz6r833
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T17:18:00Z"
---

# Page and record relations

The [relations rule](../../../../../rules/engineering/relations.yaml) says to declare each relation once. This page says how to write one, and lists the relations.

## Write a relation

Use `x-afakt-relations` with a list of distinct targets under each relation name.

```yaml
x-afakt-relations:
  part-of: [.]
  derived-from: [../../rfcs/0001-example/index.md]
```

Resolve file targets relative to the referring file. The shorthand `.` selects its directory's `index.md`, `..` selects the parent's, and `../..` selects the grandparent's. Specify the file explicitly for other directories. Use an external HTTPS URL only when the relation permits URL targets. Refer to repository pages by path.

## Link from a schema file

A definition or a field of a JSON Schema file under `api/` can have `x-afakt-relations`, also beside `$ref`. It takes only `see-also`. A schema file isn't a page, so the registry below doesn't cover it.

```json
"x-afakt-relations": {"see-also": ["../../../docs/src/rules/engineering/web.yaml#web-041"]}
```

Start each path with `../`, relative to the schema file. A path can name:

- A page of the docs, such as a term, by its file and without `#`
- A rule, by its file, then `#` and its ID
- A requirement or a constraint, by its file

`//internal/apigen:apigen_test` checks that each target is there, and that each value of `examples` fits its schema. The generated files leave out both keywords.

## Choose the direction

Choose the direction from the source type in the table. A procedure refers to its process, and a control refers to the threat it mitigates. Describe details of individual links in the body. A retired document may refer to its replacement. For security pages, the terminal status is `deprecated`.

On a trust boundary, `goes-from` names the side that opens the connection, and `goes-to` names the side that the connection goes to. The data can move in either direction. For example, a command goes from the user's account to the registry, although the images come back.

An asset or a trust boundary always has `protected-by`. Write `protected-by: []` if nothing protects it.

If a requirement has parts, afakt meets it by meeting every part.

Use `derived-from` to identify why a document exists. Use `sources` for material the author consulted, `x-afakt-code` and `x-afakt-tests` for code and evidence, `x-afakt-paths` for the files and folders that a page is about, and ordinary Markdown links for references in prose.

## Registry of relations

CUE validates the names and target formats. The following registry identifies the source and target types of each relation. A relation may limit a source to one target. The table repeats the wording of `docs/cue/relations.cue`, and `//docs:records_test` compares the two.

<!-- vale ai-tells-experimental.PassiveVoice = NO -->
<!-- vale Google.Will = NO -->
<!-- vale project.Adverbs = NO -->

| Relation | Meaning | Reverse label | Source | Target | One target |
| --- | --- | --- | --- | --- | --- |
| `part-of` | is part of | Contains | Procedure | Process | Yes |
| `part-of` | is part of | Contains | Guide | Process | Yes |
| `part-of` | is part of | Contains | System | System | Yes |
| `part-of` | is part of | Contains | Requirement | Requirement | No |
| `part-of` | is part of | Contains | RFC Page | RFC | Yes |
| `part-of` | is part of | Contains | Relationship | Object | Yes |
| `part-of` | is part of | Contains | Call to Action | Object | Yes |
| `part-of` | is part of | Contains | Attribute | Object | Yes |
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
| `describes` | describes | Described by | Architecture | System, Requirement, Constraint, Security Control, Threat | No |
| `alias-of` | is another name for | Also called | Term Alias | Term | Yes |
| `distinct-from` | isn't the same as | Isn't the same as | Term | Term | No |
| `can-cause` | can cause | Can be caused by | Fault | Fault | No |
| `can-break` | can break | Can be broken by | Fault | Requirement | No |
| `detects` | goes off for | Detected by | Alarm | Fault | No |
| `handled-by` | is handled by | Handles | Alarm | Procedure | No |
| `handled-by` | is handled by | Handles | Fault | System | Yes |
| `sent-by` | is sent by | Sends | Event | System | Yes |
| `read-by` | is read by | Reads | Event | System | No |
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

<!-- vale ai-tells-experimental.PassiveVoice = YES -->
<!-- vale Google.Will = YES -->
<!-- vale project.Adverbs = YES -->

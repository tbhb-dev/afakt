// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { z } from "astro/zod"

// The site checks only the keys its own components read. docs/cue/term.cue is the
// full, closed schema, and //docs:kb_check_test runs it on every term.
const targets = z.array(z.string())
const state = z.enum(["draft", "approved", "retired"])
const page = {
  title: z.string(),
  description: z.string(),
}

export const term = z.object({
  ...page,
  type: z.literal("Term"),
  "x-afakt-term-status": state,
  "x-afakt-everyday-word": z.boolean().default(false),
  tags: z.array(z.string()),
  sources: z.array(z.object({ resource: z.string(), title: z.string() })).default([]),
  "x-afakt-synonyms": z.array(z.object({
    label: z.string(),
    status: z.enum(["admitted", "deprecated"]),
    note: z.string().optional(),
  })).default([]),
  "x-afakt-relations": z.object({
    "derived-from": targets.default([]),
    "distinct-from": targets.default([]),
    "superseded-by": targets.default([]),
  }).default({ "derived-from": [], "distinct-from": [], "superseded-by": [] }),
})

export const alias = z.object({
  ...page,
  type: z.literal("Term Alias"),
  "x-afakt-term-alias-status": state,
  "x-afakt-alias-kind": z.enum(["initialism", "acronym", "former-name"]),
  "x-afakt-relations": z.object({
    "alias-of": targets.length(1),
    "superseded-by": targets.default([]),
  }),
})

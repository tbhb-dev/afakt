// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { z } from "astro/zod"

// The site checks only the keys its own components read. docs/cue/term.cue is the
// full, closed schema, and //docs:cue_test runs it on every term.
const state = z.enum(["draft", "approved", "retired"])
const page = {
  title: z.string(),
  description: z.string(),
  updated: z.string(),
  superseded_by: z.string().optional(),
}

export const term = z.object({
  ...page,
  type: z.literal("Term"),
  "x-afakt-term-status": state,
  tags: z.array(z.string()),
  sources: z.array(z.object({ resource: z.string(), title: z.string() })).default([]),
  "x-afakt-synonyms": z.array(z.object({
    label: z.string(),
    status: z.enum(["admitted", "deprecated"]),
    note: z.string().optional(),
  })).default([]),
  "x-afakt-distinct-from": z.array(z.string()).default([]),
})

export const alias = z.object({
  ...page,
  type: z.literal("Term Alias"),
  "x-afakt-term-alias-status": state,
  "x-afakt-alias-kind": z.enum(["initialism", "acronym", "former-name"]),
  "x-afakt-alias-of": z.string(),
})

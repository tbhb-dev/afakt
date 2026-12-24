// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineCollection } from "astro:content"
import { glob } from "astro/loaders"
import { z } from "astro/zod"

// The site checks only what it reads. docs/cue/requirement.cue has every rule, and //docs:records_test runs it.
const records = <T extends z.ZodRawShape>(folder: string, fields: T) => defineCollection({
  loader: glob({ pattern: "**/*.yaml", base: `./src/${folder}`, generateId: ({ entry }) => entry.replace(/\.yaml$/, "") }),
  schema: z.looseObject(fields),
})
const paths = z.array(z.string())

export const collections = {
  requirements: records("requirements", {
    "x-afakt-requirement-status": z.string(),
    "x-afakt-ears": z.object({
      where: z.string().optional(),
      while: z.array(z.string()).optional(),
      when: z.string().optional(),
      if: z.string().optional(),
      system: z.string(),
      shall: z.string(),
    }),
    "x-afakt-reason": z.string(),
    "x-afakt-relations": z.object({ "derived-from": paths }),
    "x-afakt-verification": z.record(z.string(), z.object({
      method: z.string(),
      level: z.enum(["part", "whole"]),
      platforms: z.array(z.string()).optional(),
      shows: z.string(),
    })).default({}),
  }),
  constraints: records("constraints", {
    sources: z.array(z.object({ resource: z.string(), title: z.string() })),
    "x-afakt-constraint-status": z.string(),
    "x-afakt-consequence": z.string(),
    "x-afakt-platforms": z.array(z.string()),
    "x-afakt-look-again": z.string(),
    "x-afakt-constraint": z.object({ "imposed-by": z.string(), fact: z.string() }),
  }),
  needs: records("needs", {
    title: z.string(),
    "x-afakt-need-status": z.string(),
    "x-afakt-need": z.object({ who: z.string(), "needs-to": z.string() }),
  }),
  systems: records("systems", {
    title: z.string(),
    description: z.string(),
    "x-afakt-system-status": z.string(),
    "x-afakt-relations": z.object({ "part-of": paths }).optional(),
  }),
}

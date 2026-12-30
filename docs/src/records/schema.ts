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
// Where an answer of the API has something.
const from = z.object({ route: z.string(), fields: z.array(z.string()) })
// What a relationship, a call to action and an attribute have in common. `part-of` names the object.
const part = { title: z.string(), "x-afakt-relations": z.object({ "part-of": paths }) }

export const collections = {
  rules: records("rules", {
    title: z.string(),
    description: z.string(),
    "x-afakt-rules-status": z.string(),
    "x-afakt-scope": z.string(),
    "x-afakt-rules": z.record(z.string(), z.object({
      level: z.enum(["must", "should"]),
      rule: z.string(),
      reason: z.string(),
      verification: z.array(z.discriminatedUnion("method", [
        z.object({ method: z.literal("test"), program: z.string(), shows: z.string() }),
        z.object({ method: z.literal("inspection"), shows: z.string() }),
      ])),
    })).default({}),
    "x-afakt-exceptions": paths.optional(),
    "x-afakt-relations": z.object({ "explained-by": paths.optional(), "see-also": paths.optional() }).optional(),
  }),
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
      level: z.enum(["part", "whole"]).optional(),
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
  objects: records("objects", {
    title: z.string(),
    "x-afakt-object-status": z.string(),
    "x-afakt-object": z.object({ "defined-in": paths, "never-shown": z.record(z.string(), z.string()).optional() }),
  }),
  relationships: records("relationships", {
    ...part,
    "x-afakt-relationship": z.object({ to: z.string(), count: z.enum(["one", "many"]), says: z.string().optional(), from: from.optional() }),
  }),
  "calls-to-action": records("calls-to-action", {
    ...part,
    "x-afakt-call-to-action": z.object({ who: z.enum(["anyone", "operator", "creator", "operator-or-creator"]), says: z.string().optional(), command: z.string().optional() }),
  }),
  attributes: records("attributes", {
    ...part,
    "x-afakt-attribute": z.object({
      kind: z.enum(["core", "metadata"]),
      from: z.union([z.string(), from]),
      values: z.record(z.string(), z.object({ words: z.string(), means: z.string().optional(), "needs-person": z.string().optional(), help: z.string().optional() })).optional(),
    }),
  }),
  systems: records("systems", {
    title: z.string(),
    description: z.string(),
    "x-afakt-system-status": z.string(),
    "x-afakt-relations": z.object({ "part-of": paths }).optional(),
  }),
}

// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineCollection } from "astro:content"
import { z } from "astro/zod"
import { file, glob } from "astro/loaders"
import { docsLoader } from "@astrojs/starlight/loaders"
import { docsSchema } from "@astrojs/starlight/schema"
import { Ajv2020 } from "ajv/dist/2020.js"
import formats from "ajv-formats"
import fields from "@fields/fields.mjs"
import schema from "@fields/schema.json"
import { generateId } from "@afakt/starlight-links"
import { collections as records } from "./records/schema"
import { alias, term } from "./terms/schema"
import { withDiagrams } from "@afakt/starlight-d2/loader"

const validate = formats(new Ajv2020({ strict: false })).compile(schema)
const extend = fields.extend({
  "x-afakt-values": z.array(z.strictObject({ text: z.string(), file: z.string(), code: z.string() })).optional(),
  "x-afakt-paths": z.array(z.string()).optional(),
  header: z.object({ note: z.string().optional(), lead: z.string().optional() }).optional(),
}).superRefine((data, ctx) => {
  const repo = Object.fromEntries(
    Object.entries(data).filter(([key]) => Object.hasOwn(schema.properties, key))
  )
  if (!validate(repo)) {
    for (const error of validate.errors!) {
      ctx.addIssue({
        code: "custom",
        path: error.instancePath.split("/").slice(1),
        message: error.message!,
      })
    }
  }
})

// The CUE schemas in docs/cue hold every rule for these types. The site checks only what it reads.
const security = z.looseObject({
  type: z.enum([
    "Security Control", "Threat", "Host Guarantee", "Trust Zone",
    "Trust Boundary", "Threat Actor", "Security Assumption", "Asset",
  ]),
  status: z.enum(["draft", "stable", "deprecated"]),
})

// These have the shared fields of docs/cue/common.cue, and a status key of their own.
const process = z.looseObject({
  type: z.enum(["Process", "Procedure", "Guide", "RFC", "RFC Page", "Web UI RFC", "Architecture"]),
  generated: z.looseObject({ at: z.string() }),
})

// The pages of systems and the index of faults read these. docs/cue/fault.cue has every rule.
const fault = z.looseObject({
  type: z.literal("Fault"),
  title: z.string(),
  generated: z.looseObject({ at: z.string() }),
  "x-afakt-fault-status": z.string(),
  "x-afakt-fault-dormant": z.boolean().default(false),
  "x-afakt-fault-leads-to": z.enum(["work-lost", "exposed", "service-down", "cannot-start", "work-blocked", "wrong-answer", "not-cleaned-up", "cannot-stop", "computer-affected"]),
  "x-afakt-fault-response": z.string(),
  "x-afakt-fault-severity": z.number(),
  "x-afakt-fault-criticality": z.number(),
  "x-afakt-tests": z.array(z.looseObject({ shows: z.string() })),
  "x-afakt-relations": z.looseObject({ "handled-by": z.tuple([z.string()]) }),
})

// The pages made from records, and the start page. docs/cue checks the records themselves.
const requirement = z.looseObject({ type: z.enum(["Requirement", "Requirement List", "Need List", "Object", "Object List", "Constraint List", "Fault List", "Schema", "Schema List", "System", "Rules", "Rule List", "Start Page", "API", "API Group"]) })

// The groups of the API. The README of each group's folder, api/server/<group>/v1 or api/core/v1, has its title and its scope.
const apiGroups = defineCollection({
  loader: glob({ pattern: ["core/v1/README.md", "server/*/v1/README.md"], base: "../api", generateId: ({ entry }) => entry.split("/").at(-3)! }),
  schema: z.strictObject({ title: z.string(), description: z.string() }),
})

const bibliographyOption = { bibliography: z.boolean().optional() }

export const collections = {
  ...records,
  apiGroups,
  bibliography: defineCollection({
    loader: file("src/bibliography.json"),
    schema: z.looseObject({ id: z.string(), type: z.string(), title: z.string() }),
  }),
  docs: defineCollection({
    loader: withDiagrams(docsLoader({ generateId })),
    schema: docsSchema({ extend: z.discriminatedUnion("type", [
      security.safeExtend(bibliographyOption),
      term.safeExtend(bibliographyOption),
      alias.safeExtend(bibliographyOption),
      process.safeExtend(bibliographyOption),
      fault.safeExtend(bibliographyOption),
      requirement.safeExtend(bibliographyOption),
      extend.safeExtend(bibliographyOption),
    ]) }),
  }),
}

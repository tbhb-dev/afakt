// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineCollection } from "astro:content"
import { z } from "astro/zod"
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
const extend = fields.superRefine((data, ctx) => {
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
  // Every docs page shows its last-updated date, and CI checks that a changed page bumps it.
  if (!("updated" in data) || !data.updated) {
    ctx.addIssue({ code: "custom", path: ["updated"], message: 'Set updated: "YYYY-MM-DD" to the date of this change.' })
  }
})

// The CUE schemas in docs/cue hold every rule for these types. The site checks only what it reads.
const security = z.looseObject({
  type: z.enum([
    "Security Control", "Threat", "Host Guarantee", "Trust Zone",
    "Trust Boundary", "Threat Actor", "Security Assumption", "Asset",
  ]),
  status: z.enum(["draft", "stable", "deprecated"]),
  updated: z.string(),
})

// These have the shared fields of docs/cue/common.cue, and a status key of their own.
const process = z.looseObject({
  type: z.enum(["Process", "Procedure", "Guide", "RFC", "RFC Page", "Architecture", "Fault"]),
  generated: z.looseObject({ at: z.string() }),
})

// The pages made from YAML records. docs/cue checks the records themselves.
const requirement = z.looseObject({ type: z.enum(["Requirement", "Requirement List", "Need List", "Constraint List", "System", "Rules", "Rule List"]) })

export const collections = {
  ...records,
  docs: defineCollection({ loader: withDiagrams(docsLoader({ generateId })), schema: docsSchema({ extend: z.discriminatedUnion("type", [security, term, alias, process, requirement, extend]) }) }),
}

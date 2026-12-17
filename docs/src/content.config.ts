// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineCollection } from "astro:content"
import { docsLoader } from "@astrojs/starlight/loaders"
import { docsSchema } from "@astrojs/starlight/schema"
import { Ajv2020 } from "ajv/dist/2020.js"
import formats from "ajv-formats"
import fields from "@fields/fields.mjs"
import schema from "@fields/schema.json"
import { generateId } from "@afakt/starlight-links"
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
})

export const collections = {
  docs: defineCollection({ loader: withDiagrams(docsLoader({ generateId })), schema: docsSchema({ extend }) }),
}

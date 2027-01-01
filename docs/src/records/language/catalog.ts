// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// CUE exports the visible structure. Its own checker enforces cross-field rules.
type Shape = {
  type?: string
  description?: string
  required?: string[]
  properties?: Record<string, Shape>
  enum?: unknown[]
  oneOf?: Shape[]
  allOf?: Shape[]
  $ref?: string
}
type Example = Record<string, unknown>
type Field = { key: string; path: string; text: string; type: string; optional: boolean; children: Field[] }

function describe({ description, properties, required, type, ...constraints }: Shape) {
  const values = Object.entries(constraints)
  if (values.length === 1 && constraints.enum) return constraints.enum.map(v => JSON.stringify(v)).join(" | ")
  return [type, ...values.map(([key, value]) => key + " " + JSON.stringify(value))].filter(Boolean).join(" · ")
}

export function catalog(schemas: Record<string, Shape>, examples: Record<string, Example>) {
  function resolve(ref: string) {
    const name = ref.replace(/^#\/components\/schemas\//, "")
    if (!Object.hasOwn(schemas, name)) throw new Error("Unknown CUE definition " + ref)
    return { name, shape: schemas[name] }
  }

  function fields(shape: Shape, prefix: string, ancestors: string[]): Field[] {
    return Object.entries(shape.properties ?? {}).map(([key, value]) => {
      const path = prefix ? prefix + "." + key : key
      const ref = value.$ref
      const child = ref ? resolve(ref).shape : value
      const text = value.description || child.description
      if (!text) throw new Error(path + " needs a CUE doc comment")
      const children = ref && ancestors.includes(ref) ? [] : fields(child, path, ref ? [...ancestors, ref] : ancestors)
      return { key, path, text, children, type: ref ? resolve(ref).name : describe(child), optional: !shape.required?.includes(key) }
    })
  }

  const kinds = new Set<string>()
  if (!schemas.Step?.oneOf?.length) throw new Error("#Step must be a union of named definitions")
  for (const [file, example] of Object.entries(examples)) {
    if (file !== "./examples/" + example.kind + ".json") throw new Error(file + " must match its declared step kind")
  }
  const entries = schemas.Step.oneOf.map(branch => {
    // For overlapping alternatives CUE puts the positive reference first,
    // followed by the alternatives to exclude. Check their kind names too.
    const ref = branch.$ref ?? branch.allOf?.[0].$ref
    if (!ref) throw new Error("Each #Step variant needs a named definition")
    const { name, shape } = resolve(ref)
    if (!shape.description) throw new Error("#" + name + " needs a CUE doc comment")
    const values = shape.properties?.kind?.enum
    const kind = values?.[0]
    if (!shape.required?.includes("kind") || values?.length !== 1 || typeof kind !== "string" || !/^[a-z][a-z0-9-]*$/.test(kind))
      throw new Error("#" + name + " needs a required kind with one lowercase URL slug")
    if (kinds.has(kind)) throw new Error("Duplicate step kind " + kind)
    kinds.add(kind)
    const all = fields(shape, "", [ref])
    const example = examples["./examples/" + kind + ".json"]

    const notes = Object.entries(example ?? {}).map(([key, value]) => {
      const field = all.find(f => f.key === key)
      if (!field) throw new Error(kind + " example has an unknown field " + key)
      return { ...field, value: JSON.stringify(value) }
    })
    return { name, kind, lead: shape.description, fields: all, example, notes }
  })
  for (const [file, example] of Object.entries(examples)) {
    if (!kinds.has(String(example.kind)))
      throw new Error(file + " must match a declared step kind")
  }
  return entries
}

export function flatten(fields: Field[]): Field[] {
  return fields.flatMap(field => [field, ...flatten(field.children)])
}

// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One component's props, read from its source when the site builds. The page
// and its Markdown copy both show them. A table that would leave something out
// stops the build.

import { existsSync, globSync, readFileSync } from "node:fs"
import { dirname, resolve } from "node:path"
import { fileURLToPath } from "node:url"
import { builtinResolvers, defaultHandlers, makeFsImporter, parse, utils } from "react-docgen"

const list = new Intl.ListFormat("en")
const code = text => "`" + text + "`"

// Follow the package's own imports, so that a type from another file shows its
// values. Types from other packages stay names.
const importer = makeFsImporter((path, folder) => {
  const base = resolve(folder, path)
  const file = path.startsWith(".") && [".tsx", ".ts", "/index.ts"].map(end => base + end).find(existsSync)
  if (!file) throw Object.assign(new Error("Not a source file: " + path), { code: "MODULE_NOT_FOUND" })
  return file
})

// A page passes a component's text. Its imports start from its file.
function find(source) {
  const root = dirname(dirname(fileURLToPath(import.meta.resolve("@afakt/ui/Button/Button.tsx"))))
  return globSync("*/*.tsx", { cwd: root }).map(file => resolve(root, file))
    .find(file => readFileSync(file, "utf8") === source)
}

// Name each element or Radix part whose props the component also takes.
const inherited = source => (documentation, component) => {
  const found = new Set()
  function visit(type, except) {
    if (type.isTSParenthesizedType()) return visit(type.get("typeAnnotation"), except)
    if (type.isTSIntersectionType() || type.isTSUnionType()) return type.get("types").forEach(part => visit(part, except))
    if (type.isTSTypeLiteral() || type.isTSInterfaceDeclaration() && !type.node.extends?.length) return
    const text = utils.printValue(type)
    if (type.isTSTypeReference() && type.get("typeName").isIdentifier()) {
      if (/^Omit(Each)?</.test(text)) {
        const [from, names] = type.get("typeParameters").get("params")
        return visit(from, utils.printValue(names).match(/\w+/g))
      }
      const local = utils.resolveGenericTypeAnnotation(type)
      if (local) return visit(local, except)
    }
    const [, element, scope, part] = text.match(/^React\.ComponentProps<(?:'(\w+)'|typeof (\w+)\.(\w+))>$/) ?? []
    const radix = scope && source.match(new RegExp(`import {[^}]*?\\b(?:(\\w+) as )?${scope}\\b(?! as)[^}]*} from 'radix-ui'`))
    if (!element && !radix) return documentation.set("unnamed", text)
    const root = radix?.[1] ?? scope
    found.add((element ? `the HTML ${code(element)} element`
      : `the Radix ${code(root.replace("unstable_", ""))} ${part.toLowerCase()}`) +
      (except ? `, except ${list.format(except.map(code))}, which it sets itself` : ""))
  }
  for (const type of utils.getTypeFromReactComponent(component)) visit(type)
  if (found.size) documentation.set("note", `Also accepts the props of ${list.format(found)}.`)
}

// Put a type or value on one line, without its comments.
const flat = text => text.replace(/\/\*\*.*?\*\/\s*/gs, "").trim().replace(/^\| /, "")
  .replace(/,?\s*\n\s*(?=[})])/g, " ")
  .replace(/(?<=[{(|&,])\s*\n\s*|\s*\n\s*(?=[|&])/g, " ")
  .replace(/\s*\n\s*/g, "; ")

// Show the values behind a type's name.
function show({ name, value, elements, raw = value ?? name }) {
  if (raw.startsWith("keyof ") && elements) return elements.map(key => `'${key.value.replace(/^['"]|['"]$/g, "")}'`).join(" | ")
  if (name !== "Array" || !raw.endsWith("[]")) return flat(raw)
  const item = show(elements[0])
  const group = elements[0].type === "function" || ["union", "intersection"].includes(elements[0].name)
  return (raw.startsWith("readonly ") ? "readonly " : "") + (group ? `(${item})` : item) + "[]"
}

/** Reads the props of the component named `of` from its source text. */
export function propsTable(source, of) {
  const doc = parse(source, {
    filename: find(source) ?? of + ".tsx", importer,
    handlers: [...defaultHandlers, inherited(source)],
    resolver: new builtinResolvers.FindAllDefinitionsResolver(),
  }).find(found => found.displayName === of)
  if (!doc) throw new Error(`PropsTable: no component named ${of}`)
  if (doc.unnamed) throw new Error(`PropsTable: ${of} inherits the props of ${doc.unnamed}, which has no name to show`)
  const rows = Object.entries(doc.props ?? {}).map(([name, prop]) => ({
    name,
    type: prop.tsType ? show(prop.tsType) : "unknown",
    required: prop.required ? "Yes" : "No",
    fallback: prop.defaultValue ? flat(prop.defaultValue.value) : "",
    description: (prop.description ?? "").replace(/\s+/g, " "),
  }))
  if (!rows.length) throw new Error(`PropsTable: ${of} lists no props`)
  for (const { name, type, description } of rows) {
    if (type === "unknown") throw new Error(`PropsTable: the type of ${of}.${name} is unknown`)
    if (!description) throw new Error(`PropsTable: ${of}.${name} has no TSDoc description`)
  }
  return { note: doc.note, rows }
}

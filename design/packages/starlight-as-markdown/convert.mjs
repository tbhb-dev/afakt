// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { unified } from "unified"
import directive from "remark-directive"
import gfm from "remark-gfm"
import mdx from "remark-mdx"
import parse from "remark-parse"
import stringify from "remark-stringify"
import { stringify as yaml } from "yaml"

const markdown = unified().use(parse).use(gfm).use(directive)
const jsx = markdown().use(mdx)
const writer = unified().use(gfm).use(stringify, { bullet: "-", fences: true })
const text = value => ({ type: "text", value })
const paragraph = children => ({ type: "paragraph", children })
const label = value => paragraph([{ type: "strong", children: [text(value)] }])
const link = (url, children) => ({ type: "link", url, children })
// Inline JSX can expand to blocks (for example, two slots on consecutive
// lines). Split the enclosing paragraph so block boundaries survive writing.
function blocks(children) {
  const result = []
  let inline = []
  function flush() {
    if (inline.some(n => n.type !== "text" || n.value.trim())) result.push(paragraph(inline))
    inline = []
  }
  for (const child of children) {
    if (["paragraph", "blockquote", "list", "heading", "table", "code"].includes(child.type)) {
      flush()
      result.push(child)
    } else inline.push(child)
  }
  flush()
  return result
}

const group = ({ children }) => children
const components = {
  Aside: ({ title, type, children }) => ({
    type: "blockquote", children: [label(title || type || "Note"), ...children],
  }),
  Tabs: group,
  TabItem: ({ label: name, children }) => [label(name), ...children],
  Steps: group,
  CardGrid: group,
  Card: ({ title, children }) => [label(title), ...children],
  LinkCard: ({ title, href, description }) => paragraph([
    link(href, [text(title)]), ...(description ? [text(" — " + description)] : []),
  ]),
  a: ({ href, children }) => link(href, children),
  img: ({ src, alt }) => ({ type: "image", url: src, alt }),
}

// Read import bindings without evaluating any page JavaScript.
function bindings(tree) {
  const imports = new Map()
  for (const node of tree.children) {
    if (node.type !== "mdxjsEsm") continue
    for (const statement of node.data.estree.body) {
      if (statement.type !== "ImportDeclaration") continue
      for (const specifier of statement.specifiers) {
        imports.set(specifier.local.name, statement.source.value)
      }
    }
  }
  return imports
}

export function writeMarkdown(tree, { title, description }) {
  const frontmatter = yaml({ title, description })
  return "---\n" + frontmatter + "---\n\n" + writer.stringify(tree)
}

export function convert(body, { title, description, isMdx, registry = {}, before = [], after = [], resolve, image, diagram, transform }) {
  const tree = (isMdx ? jsx : markdown).parse(body)
  transform?.(tree)
  const imports = bindings(tree)
  const handlers = new Map(Object.entries({ ...components, ...registry }))

  function expand(node) {
    if (node.type === "mdxjsEsm" || node.type.endsWith("Expression")) return []
    if (node.type === "html" && node.value.startsWith("<!--")) return []
    if (node.children) node.children = node.children.flatMap(expand)
    if (node.type === "paragraph") return blocks(node.children)
    if (node.type === "containerDirective" && ["tip", "note", "caution", "danger"].includes(node.name)) {
      const title = node.children[0]?.data?.directiveLabel ? node.children.shift() : label(node.name)
      return { type: "blockquote", children: [title, ...node.children] }
    }
    // remark-directive also recognizes ordinary text like UTC−04:00.
    if (node.type.endsWith("Directive")) return text(body.slice(node.position.start.offset, node.position.end.offset))
    if (node.type !== "mdxJsxFlowElement" && node.type !== "mdxJsxTextElement") return node
    const name = node.name ?? "Fragment"
    // A live preview imported from an example module is represented by its enclosing
    // Example's source, so it becomes its name. Anything else needs a handler.
    const preview = /\.example\.tsx$/.test(imports.get(name) ?? "")
    const handler = handlers.get(name) ?? (preview ? () => ({ type: "text", value: name }) : undefined)
    if (!handler) throw new Error("Unregistered MDX component: " + name)
    const props = Object.fromEntries(node.attributes.map(({ name, value }) =>
      [name, value?.value ?? value ?? true]))
    const output = handler({ ...props, children: node.children, imports, image })
    return node.type === "mdxJsxFlowElement" ? blocks([output].flat()) : output
  }

  function rewrite(node) {
    if (node.type === "image") {
      if (/^(?!\/|\w+:).*\.d2$/.test(node.url)) {
        return { type: "code", lang: "d2", value: diagram(node.url).trimEnd() }
      }
      // The page holds the drawing as markup, so its description stands in for it here.
      if (node.url.endsWith(".diagram.svg")) return text("Diagram: " + node.alt)
      node.url = image(node.url, node.alt)
    }
    if (node.url) node.url = resolve(node.url)
    if (node.children) node.children = node.children.map(rewrite)
    if (node.type === "paragraph" && node.children.length === 1 && node.children[0].type === "code") {
      return node.children[0]
    }
    return node
  }

  const page = expand(tree)
  page.children = [...before, ...page.children, ...after]
  return writeMarkdown(rewrite(page), { title, description })
}

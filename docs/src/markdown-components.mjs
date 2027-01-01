// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { readFileSync } from "node:fs"
import { dark, light } from "@afakt/tokens/values"
import Color from "colorjs.io"
import { citation } from "./citations.mjs"
import { propsTable } from "./props-table.mjs"

const text = value => ({ type: "text", value })
const paragraph = children => ({ type: "paragraph", children })
const bold = value => ({ type: "strong", children: [text(value)] })
const line = value => paragraph([bold(value)])
const code = value => ({ type: "inlineCode", value })
const table = rows => ({
  type: "table",
  children: rows.map(row => ({
    type: "tableRow",
    children: row.map(value => ({
      type: "tableCell", children: typeof value === "string" ? [text(value)] : [value].flat(),
    })),
  })),
})

function raw({ imports, source }) {
  const path = imports.get(source)
  if (!path?.startsWith("@afakt/ui/") || !path.endsWith("?raw")) throw new Error("Unknown source " + source)
  return readFileSync(new URL(import.meta.resolve(path.slice(0, -4))), "utf8")
}

// Backticks mark code in a description, so each second part is code.
const prose = value => value.split("`").map((part, i) => i % 2 ? code(part) : text(part))

function PropsTable(props) {
  const { note, rows } = propsTable(raw(props), props.of)
  const listed = table([["Prop", "Type", "Required", "Default", "Description"], ...rows.map(row => [
    code(row.name), code(row.type), row.required, row.fallback && code(row.fallback), prose(row.description),
  ])])
  return note ? [paragraph(prose(note)), listed] : listed
}

function TokenTable({ prefix, contrast }) {
  const names = Object.keys(light).filter(name => name.startsWith(prefix + "."))
  const rows = [["Token", "Light", "Dark"]]
  if (contrast) rows[0].push("Light on " + contrast, "Dark on " + contrast)
  for (const name of names) {
    const values = [light, dark].map(mode => mode[name])
    const row = [code(name), ...values.map(v => code(typeof v === "string" ? v : JSON.stringify(v)))]
    if (contrast) {
      for (const mode of [light, dark]) {
        const colors = [mode[name], mode[contrast]]
        if (!colors.every(color => /^#[\da-f]{6}$/i.test(color))) {
          row.push("")
          continue
        }
        const [fg, bg] = colors
        row.push(new Color(bg).contrast(fg, "WCAG21").toFixed(2) + ":1")
      }
    }
    rows.push(row)
  }
  return table(rows)
}

function slot(name, children) {
  if (!name) return children
  const body = children.some(node => node.type === "paragraph") ? children : [paragraph(children)]
  return [line(name === "do" ? "Do" : "Don’t"), ...body]
}

export default {
  Example: props => ({
    type: "code", lang: "tsx", value: raw(props)
      .replace(/^(\/\/ (SPDX-License-Identifier|Copyright).*\n)+\n?/, "")
      .replace(/from '\.\.?\/[\w/-]+'/g, "from '@afakt/ui'").trimEnd(),
  }),
  PropsTable,
  // A frame can't go into Markdown, so the page links to the mockup.
  Mockup: ({ name, title, state }) => paragraph([{
    type: "link", url: "/mockups/" + name + "/index.html" + (state ? "?state=" + state : ""), children: [text("Mockup: " + title)],
  }]),
  TokenTable,
  // The numbered example on the page already describes every point in the diagram.
  FirstSuccess: () => [],
  GuardStepper: () => [],
  CitationList: ({ children }) => ({
    type: "list", ordered: false, spread: false,
    children: children.map(entry => ({ type: "listItem", children: [entry] })),
  }),
  Cite: ({ source, locator }) => {
    const { id, label } = citation(source, locator)
    return { type: "link", url: "#" + id, children: [text(label)] }
  },
  Citation: ({ source }) => {
    const { id, prefix, title, href, suffix } = citation(source)
    return paragraph([
      { type: "html", value: `<a id="${id}"></a>` },
      text(prefix),
      { type: "emphasis", children: [{ type: "link", url: href, children: [text(title)] }] },
      text(suffix),
    ])
  },
  WorkedExample: ({ id, title, children }) => [
    { type: "html", value: `<a id="${id}"></a>` },
    { type: "blockquote", children: [line(title), ...children] },
  ],
  DoDont: ({ rule, children }) => [line(rule), ...children],
  Fragment: props => slot(props.slot, props.children),
  Button: props => slot(props.slot, [{ type: "strong", children: props.children }]),
  TermHelp: ({ term, definition }) => text(term + " — " + definition),
  AlarmBadge: ({ level, state }) => text([level, state].map(word => word[0].toUpperCase() + word.slice(1)).join(" · ")),
  IconButtonName: ({ label }) => text(label),
  RetryLimitField: props => slot(props.slot, [code("<RetryLimitField guided={" + props.guided + "} />")]),
  a: ({ href, children, image }) => ({
    type: "link", url: href === "tokenFile" ? image(href) : href, children,
  }),
}

// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import ELK from 'elkjs/lib/elk.bundled.js'

const { JS_BINARY__EXECROOT: root, AFAKT_ELK_GRAPH, AFAKT_ELK_OUT, AFAKT_ELK_OPTIONS } = process.env
const { routes } = await import(pathToFileURL(resolve(root, AFAKT_ELK_GRAPH)).href)
const { node, label, layout } = JSON.parse(AFAKT_ELK_OPTIONS)

const elk = new ELK()
const layouts = Object.create(null)
for (const [name, { stops, edges }] of Object.entries(routes)) {
  const graph = await elk.layout({
    id: name,
    layoutOptions: layout,
    children: Object.keys(stops).map(id => ({ id, width: node.width, height: node.height })),
    edges: edges.map(([from, to, text], i) => {
      for (const stop of [from, to]) {
        if (!Object.hasOwn(stops, stop)) {
          throw new Error(`Route "${name}", edge ${i + 1} "${from}" to "${to}": unknown stop "${stop}"`)
        }
      }
      return {
        id: String(i), sources: [from], targets: [to],
        labels: [{ text, width: Math.ceil(text.length * label.char_width) + label.padding, height: label.height }],
      }
    }),
  })
  layouts[name] = {
    width: graph.width, height: graph.height,
    stops: graph.children.map(({ x, y, width, height }) => ({ x, y, width, height })),
    connectors: graph.edges.map(({ sections, labels }) => {
      const { startPoint, bendPoints = [], endPoint } = sections[0]
      const { x, y, width, height } = labels[0]
      return {
        points: [startPoint, ...bendPoints, endPoint].map(p => `${p.x},${p.y}`).join(' '),
        x: x + width / 2, y: y + height / 2,
      }
    }),
  }
}
writeFileSync(resolve(root, AFAKT_ELK_OUT), `${JSON.stringify(layouts, null, 2)}\n`)

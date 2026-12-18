import ELK from 'elkjs/lib/elk.bundled.js'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { routes } from './routes.ts'


const elk = new ELK()
const layouts = {}
for (const [name, { stops, edges }] of Object.entries(routes)) {
  const graph = await elk.layout({
    id: name,
    layoutOptions: {
      'elk.algorithm': 'layered',
      'elk.direction': 'RIGHT',
      'elk.edgeRouting': 'ORTHOGONAL',
      'elk.layered.cycleBreaking.strategy': 'MODEL_ORDER',
      'elk.layered.considerModelOrder.strategy': 'NODES_AND_EDGES',
      'elk.layered.crossingMinimization.forceNodeModelOrder': 'true',
      'elk.layered.spacing.nodeNodeBetweenLayers': '8',
      'elk.spacing.edgeNode': '16',
      'elk.layered.spacing.edgeNodeBetweenLayers': '6',
      'elk.spacing.edgeLabel': '6',
      'elk.layered.edgeLabels.sideSelection': 'SMART_UP',
    },
    children: Object.keys(stops).map(id => ({ id, width: 132, height: 132 })),
    edges: edges.map(([from,to,text], i) => ({
      id: String(i), sources: [from], targets: [to],
      // IBM Plex Mono advances by 0.6 em. Reserve extra space for the halo and return arrow.
      labels: [{ text, width: Math.ceil(text.length * 8.4) + 16, height: 22 }],
    })),
  })
  layouts[name] = {
    width: graph.width, height: graph.height,
    stops: graph.children.map(({x,y,width,height}) => ({x,y,width,height})),
    connectors: graph.edges.map(({sections,labels}) => {
      const {startPoint, bendPoints = [], endPoint} = sections[0]
      const {x,y,width,height} = labels[0]
      return { points: [startPoint,...bendPoints,endPoint].map(p => p.x + ',' + p.y).join(' '),
        x: x + width / 2, y: y + height / 2 }
    }),
  }
}
const output = new URL('./layout.json', import.meta.url)
const json = JSON.stringify(layouts, null, 2) + '\n'
if (!existsSync(output) || readFileSync(output, 'utf8') !== json) writeFileSync(output, json)

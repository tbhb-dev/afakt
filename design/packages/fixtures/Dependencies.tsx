import React from 'react'
import ELK, { type ElkNode } from 'elkjs/lib/elk.bundled.js'
import { graphs } from './sb-c33-dataviz-states'
import { series } from './sb-c33-dataviz-states'
import { Chart, Values, ink, neutral } from '@afakt/ui'
import { CountBadge } from '@afakt/ui'
import { at } from './Evidence'

const elk = new ELK()
function route(area: string) {
  const edges = graphs[area]
  const nodes = [...new Set(edges.flatMap(([a, b]) => [a, b]))]
  return { edges, nodes, pipeline: area === 'Factory' || area === 'Release', current: edges[1][1] }
}
export function Dependencies({ area }: { area: string }) {
  const id = React.useId()
  const { edges, nodes, pipeline, current } = route(area)
  return (
    <Chart
      title={area + ' · ' + current}
      finding={
        pipeline ? (
          'Review queue counts and limits before advancing.'
        ) : (
          <>
            Blocked · <a href={'#' + id + 'wait'}>{edges[1][0]} result missing</a> · Sam Park due{' '}
            {at(90)}
          </>
        )
      }
    >
      <Diagram area={area} />
      {pipeline ? (
        <Values
          caption="Queue monitor"
          headers={['Step', 'Waiting', 'Oldest', 'Limit', 'Onward', 'Returns']}
          rows={nodes.map((name, i) => [
            name,
            <CountBadge value={series.depth[i]} />,
            series.prior[i] + ' min',
            '30 min',
            ...[false, true].map(
              (back) =>
                edges
                  .filter(([a, , gate]) => a === name && (gate === 'Retry') === back)
                  .map(([, b, gate]) => gate + ' → ' + b)
                  .join(', ') || 'None',
            ),
          ])}
        />
      ) : (
        <Values
          caption="Incoming dependencies"
          headers={['Prerequisite', 'Dependent', 'Gate', 'State', 'Owner', 'Due']}
          rows={edges.map(([a, b, gate], i) => [
            <a href={'#' + id + (area === 'Platform' || i ? 'wait' : 'ready')}>{a}</a>,
            b,
            gate,
            area === 'Platform' || i ? 'Missing' : 'Passed',
            area === 'Platform' || i ? 'Sam Park' : 'Ada Chen',
            at(area === 'Platform' || i ? 90 : 45),
          ])}
        />
      )}
      {!pipeline && (
        <>
          {area !== 'Platform' && (
            <p id={id + 'ready'}>
              {edges[0][0]} · {edges[0][2]} confirmed at {at(45)}.
            </p>
          )}
          <p id={id + 'wait'}>
            {edges[1][0]} · {edges[1][2]} check pending.{' '}
            {area === 'Platform' && 'One shared host wait.'}
          </p>
        </>
      )}
    </Chart>
  )
}

export function Diagram({ area }: { area: string }) {
  const id = React.useId()
  const { edges, nodes, pipeline, current } = route(area)
  const [graph, set] = React.useState<ElkNode>()
  React.useEffect(() => {
    elk
      .layout({
        id: 'route',
        layoutOptions: {
          'elk.algorithm': 'layered',
          'elk.direction': 'RIGHT',
          'elk.layered.cycleBreaking.strategy': 'MODEL_ORDER',
          'elk.layered.considerModelOrder.strategy': 'NODES_AND_EDGES',
          'elk.edgeRouting': 'ORTHOGONAL',
          'elk.layered.spacing.nodeNodeBetweenLayers': '24',
          'elk.spacing.edgeNode': '8',
          'elk.spacing.nodeNode': '40',
        },
        children: nodes.map((id) => ({ id, width: 128, height: 74 })),
        edges: edges.map(([a, b, label], i) => ({
          id: String(i),
          sources: [a],
          targets: [b],
          labels: [{ text: label, width: 68, height: 24 }],
        })),
      })
      .then(set)
  }, [area])
  return (
    <div className="network">
      {graph && (
        <svg
          role="img"
          aria-label={area + ' dependencies, listed below'}
          viewBox={'0 0 ' + graph.width + ' ' + graph.height}
        >
          <defs>
            <marker id={id} markerWidth="7" markerHeight="7" refX="7" refY="3.5" orient="auto">
              <path d="M0 0L7 3.5L0 7Z" fill={neutral} />
            </marker>
          </defs>
          {graph.edges?.map(({ sections, labels }, i) => {
            const { startPoint, bendPoints = [], endPoint } = sections![0]
            const label = labels![0]
            const note = label.text === 'Citation'
            return (
              <g key={i}>
                <polyline
                  points={[startPoint, ...bendPoints, endPoint]
                    .map((p) => p.x + ',' + p.y)
                    .join(' ')}
                  stroke={neutral}
                  fill="none"
                  strokeWidth={edges[i][3] ? 1 : 2}
                  strokeDasharray={note ? '4 3' : undefined}
                  markerEnd={note ? undefined : 'url(#' + id + ')'}
                />
                <text x={label.x! + 34} y={label.y! + 15}>
                  {label.text}
                </text>
              </g>
            )
          })}
          {graph.children?.map(({ id: name, x, y, width, height }, i) => (
            <g key={name} transform={'translate(' + x + ',' + y + ')'}>
              <rect
                width={width}
                height={height}
                fill="var(--afakt-color-surface-level-1)"
                stroke={name === current ? ink : neutral}
                strokeWidth={name === current ? 3 : 1}
              />
              <text x="64" y="23">
                {name}
              </text>
              <text x="64" y="44">
                {name === current
                  ? pipeline
                    ? 'Current · ' + series.depth[i]
                    : 'Current'
                  : !pipeline && (name === edges[1][0] || area === 'Platform')
                    ? 'Missing'
                    : pipeline
                      ? series.depth[i] + ' waiting'
                      : 'Ready'}
              </text>
              {pipeline && (
                <text x="64" y="64">
                  {series.prior[i]} / 30 min
                </text>
              )}
            </g>
          ))}
        </svg>
      )}
    </div>
  )
}

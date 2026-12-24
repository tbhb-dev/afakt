import { CountBadge } from '../CountBadge'
import { RecordText } from '../RecordText/RecordText'
import React, { useId, useState } from 'react'
import { Time } from '../Time/Time'
import { routes, type Workflow, type Route } from './routes'
import layouts from './layout.json'
import { ConnectorLegend, Branch, Merge, Retry, Stop, Terminal, ConnectorSegment, type ConnectorState, type State } from './primitives'
import './line-overview.css'

export type LineOverviewSnapshot = {
  title: string
  path: string[]
  queues: Record<string, [number, number, number, number]>
  pending?: string
  moving?: string
}
export function LineOverview({ workflow, snapshot, updated, stale }: {
  /** The workflow whose stages and routes to draw. */
  workflow: Workflow
  /** Where the work is. `path` lists the stages passed so far, with the current one last. `queues` holds four numbers for each stage: how many wait, the oldest wait in minutes, the wait limit in minutes, and the faults. `pending` names a next stage that isn't confirmed, and `moving` names a stage whose handoff awaits a receipt. */
  snapshot: LineOverviewSnapshot
  /** When the snapshot was taken, in ISO 8601 format. */
  updated?: string
  /** Shows `updated` as the last good time of a stale snapshot. */
  stale?: boolean
}) {
  const [selected, set] = useState('')
  const id = useId()
  const layout = layouts[workflow]
  const { stops, edges }: Route = routes[workflow]
  const { title, path, queues, pending, moving } = snapshot
  const links = edges.map(([from, to, label], i) => {
    const actual = path.some((step, j) => step === from && path[j + 1] === to)
    const state: ConnectorState = actual ? 'Traversed' : pending === to && path.at(-1) === from ? 'Unconfirmed' : 'Possible'
    return { from, to, label, state, geometry: layout.connectors[i] }
  })
  const rows = Object.entries(stops).map(([name, phases]) => {
    const onward = links.filter(e => e.from === name)
    const [queue, minutes, limit, faults] = queues[name] ?? [0,0,0,0]
    const state: State = path.at(-1) === name ? 'Current' : path.includes(name) ? 'Traversed'
      : pending === name ? 'Unconfirmed' : faults ? 'Faulted' : !onward.length ? 'Terminal' : 'Possible'
    const Stage = !onward.length ? Terminal : Stop
    const description = onward.map(e => e.label + ' → ' + e.to + ' · ' + e.state).join('. ') || 'Exit'
    const button = <span className="reticle"><Stage {...{ name, queue, minutes, faults, state, description }}
      selected={selected === name} onClick={() => set(selected === name ? '' : name)} /></span>
    return { name, phases, queue, minutes, limit, faults, state, onward, description, button }
  })
  return (
    <section className="line-overview">
      <h2>{title}</h2>
      <p>Current · {path.at(-1)}{updated && <> · {stale ? 'Stale · Last good' : 'Updated'} <Time iso={updated} /></>}</p>
      <p className="muted">▲ Faults at top left · Waiting at top right · Oldest wait below right</p>
      <ConnectorLegend />
      <svg className="route-map" viewBox={`0 0 ${layout.width} ${layout.height}`} aria-label={title}>
        <defs>
          <marker id={id} markerUnits="userSpaceOnUse" markerWidth="9" markerHeight="9" refX="9" refY="4.5" orient="auto">
            <path d="M0 0L9 4.5L0 9Z" fill="var(--afakt-color-border-control)" />
          </marker>
        </defs>
        <g aria-hidden="true">
          {rows.map(({ name }) => (
            <Merge key={name}>
              {links.filter(e => e.to === name).map(({ from, label, state, geometry }) => {
                const Segment = label.startsWith('If ') ? Branch : label.startsWith('↩ ') ? Retry : ConnectorSegment
                return <Segment key={from} marker={id} geometry={geometry} label={label.replace(/^(If|↩) /, '')}
                  state={from === selected && state === 'Possible' ? 'Selected' : state} />
              })}
            </Merge>
          ))}
        </g>
        {rows.map(({name,button}, i) => (
          <foreignObject key={name} {...layout.stops[i]}>{button}</foreignObject>
        ))}
      </svg>
      <ol className="route-rows">
        {rows.map(({name,button,onward}) => (
          <li key={name}>
            {button}
            {onward.map(e => <div key={e.to}><RecordText>{e.label + ' → ' + e.to + ' · ' + e.state}</RecordText></div>)}
          </li>
        ))}
      </ol>
      {moving && <p>Handoff awaiting receipt · {moving} → {links.find(e => e.from === moving)?.to}</p>}
      <div className="row">
        <span className="reticle"><button disabled={!selected} onClick={() => set('')}>Clear filter</button></span>
        <span role="status">{selected || 'All steps'}</span>
        <a href={'#' + id + '-details'}>View queue details</a>
      </div>
      <table id={id + '-details'} tabIndex={-1}>
        <caption>Queue details · {title}</caption>
        <thead><tr>{['Step','Waiting','Oldest','Limit','Faults','Routes','Workflow phases'].map(h => <th key={h}>{h}</th>)}</tr></thead>
        <tbody>
          {rows.filter(r => !selected || selected === r.name).map(r => (
            <tr key={r.name}>
              <th scope="row">{r.name} · {r.state}</th>
              <td data-label="Waiting"><CountBadge value={r.queue} /></td>
              <td data-label="Oldest"><RecordText>{r.minutes ? r.minutes + ' min' : 'None'}</RecordText></td>
              <td data-label="Limit"><RecordText>{r.limit ? r.limit + ' min' : 'None'}</RecordText></td>
              <td data-label="Faults"><CountBadge value={r.faults} fault /></td>
              <td data-label="Routes"><RecordText>{r.description}</RecordText></td>
              <td data-label="Workflow phases">{r.phases.split(' ').join(', ')}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}

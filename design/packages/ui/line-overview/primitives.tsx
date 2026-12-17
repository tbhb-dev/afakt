import { CountBadge } from '../CountBadge'
import React from 'react'
import './primitives.css'

const symbols = { Current: '●', Traversed: '✓', Possible: '◇', Unconfirmed: '?', Terminal: '■', Faulted: '▲', Selected: '◆' }
export type State = keyof typeof symbols
export type ConnectorState = 'Traversed' | 'Possible' | 'Unconfirmed' | 'Faulted' | 'Selected'

export function Stop({ name, state, queue, minutes, faults, selected, description, onClick, terminal = false }: {
  name: string; state: State; queue: number; minutes: number; faults: number
  terminal?: boolean; selected: boolean; description: string; onClick: () => void
}) {
  const display = selected ? 'Selected' : state
  return (
    <button className="route-stop" data-state={state} data-terminal={terminal}
      aria-pressed={selected} aria-current={state === 'Current' ? 'step' : undefined}
      aria-description={`${state}. ${faults} faults, ${queue} waiting, oldest wait ${queue ? minutes + ' minutes' : 'none'}. ${description}`}
      onClick={onClick}>
      <span className="route-corners">
        <CountBadge value={faults} fault />
        <CountBadge value={queue} />
        <b>{symbols[display]}</b>
        <CountBadge value={minutes} unit=" m" />
      </span>
      <strong>{name}</strong>
      <span className="tbhbdev-label">{selected && '✓ '}{display}</span>
    </button>
  )
}

export function ConnectorLegend() {
  return (
    <p className="route-legend muted">
      {['Traversed', 'Possible', 'Unconfirmed'].map(state => (
        <span key={state}>
          <svg className="route-connector" data-state={state} viewBox="0 0 32 8" aria-hidden="true">
            <polyline points="2,4 30,4" />
          </svg>
          {state}
        </span>
      ))}
      <span>↩ Retry</span>
    </p>
  )
}

type SegmentProps = {
  geometry: { points: string; x: number; y: number }
  state: ConnectorState
  label: string
  marker: string
}
export function Annotation({ x, y, children }: { x: number; y: number; children: React.ReactNode }) {
  return <text className={/\d/.test(String(children)) ? 'record-id' : undefined} x={x} y={y} textAnchor="middle" dominantBaseline="central">{children}</text>
}
export function ConnectorSegment({ geometry, state, label, marker }: SegmentProps) {
  return (
    <g className="route-connector" data-state={state}>
      <polyline points={geometry.points} markerEnd={`url(#${marker})`} />
      <Annotation x={geometry.x} y={geometry.y}>
        {label}
        {state === 'Unconfirmed' && label !== state && <tspan x={geometry.x} dy="1.2em">{state}</tspan>}
      </Annotation>
    </g>
  )
}

// Branches and retries carry their condition in the label. A merge shares the target stage.
export function Branch(props: SegmentProps) {
  return <ConnectorSegment {...props} label={'If ' + props.label} />
}
export function Retry(props: SegmentProps) {
  return <ConnectorSegment {...props} label={'↩ ' + props.label} />
}
export function Merge({ children }: { children: React.ReactNode }) {
  return <g>{children}</g>
}
export function Terminal(props: React.ComponentProps<typeof Stop>) {
  return <Stop {...props} terminal state={props.faults ? 'Faulted' : props.state} />
}

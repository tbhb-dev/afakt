// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A run of a workflow with invented data. The canvas is a stand-in with fixed positions.
import { AppShell, AppShellContent, AppShellHeader } from '@afakt/ui/AppShell'
import { Button } from '@afakt/ui/Button'
import { CodeBlock } from '@afakt/ui/CodeBlock'
import { Countdown } from '@afakt/ui/Countdown'
import { Label } from '@afakt/ui/Label'
import { PageHeader } from '@afakt/ui/PageHeader'
import { QualityMark } from '@afakt/ui/QualityMark'
import { Select } from '@afakt/ui/Select'
import { SidePanel } from '@afakt/ui/SidePanel'
import { StateChip } from '@afakt/ui/StateChip'
import { StructuredList } from '@afakt/ui/StructuredList'
import { Time } from '@afakt/ui/Time'
import { Annotation, ConnectorSegment } from '@afakt/ui/line-overview/primitives.tsx'
import '@afakt/ui/styles.css'
import { useCallback, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'
import './run.mockup.css'

type State = 'Completed' | 'Running' | 'Waiting' | 'WaitingTimer' | 'WaitingEvent' | 'Failed' | 'Skipped' | 'Unknown'
type Step = {
  id: string
  kind: string
  mark: string
  state: State
  note?: string
  summary: string
  waitFor?: string
  deadline?: string
  x: number
  y: number
  h: number
}
type Selection = { kind: 'step'; id: string } | { kind: 'route'; to: string } | null
type Wire = readonly [from: string, to: string, points: string, label: string, x: number, y: number, taken: boolean, unconfirmed?: boolean]

const AS_OF = '2026-01-15T17:20:00Z'

function secondsUntil(deadline?: string) {
  if (!deadline) return 0
  return Math.max(0, Math.round((Date.parse(deadline) - Date.parse(AS_OF)) / 1000))
}

// In the order that the run reached them. The last two weren't reached.
const BASE_STEPS: Step[] = [
  { id: 'test', kind: 'Script', mark: '$', state: 'Completed', note: 'visit 2 of 3', summary: 'Passed on visit 2 after fix ran.', x: 224, y: 8, h: 88 },
  { id: 'route', kind: 'Decision', mark: '⋔', state: 'Completed', note: 'visit 2', summary: 'Matched route 3 on visit 2 and sent the run to checks.', x: 224, y: 120, h: 248 },
  { id: 'fix', kind: 'Agent', mark: '✳', state: 'Completed', note: 'visit 1', summary: 'Ran on visit 1 and looped back to test.', x: 0, y: 120, h: 88 },
  { id: 'checks', kind: 'Parallel', mark: '‖', state: 'Running', note: '3 branches', summary: 'Started three branches after route matched.', x: 224, y: 404, h: 88 },
  { id: 'scan', kind: 'Script', mark: '$', state: 'Running', note: '1 min 40 s', summary: 'Still running its checks on the build.', x: 0, y: 528, h: 88 },
  { id: 'notes', kind: 'Agent', mark: '✳', state: 'Failed', note: 'no answer', summary: 'Ended without an answer. No alarm is raised.', x: 224, y: 528, h: 88 },
  { id: 'approve', kind: 'Approval', mark: '@', state: 'Waiting', note: 'by 18:00', summary: 'Waits for a person to approve or reject the release.', x: 448, y: 528, h: 88 },
  { id: 'draft', kind: 'Script', mark: '$', state: 'Skipped', summary: 'Not reached because route 3 matched first.', x: 0, y: 404, h: 88 },
  { id: 'stable', kind: 'Script', mark: '$', state: 'Skipped', summary: 'Not reached because the ref is a branch, not a tag.', x: 448, y: 404, h: 88 },
]

const WAITING_STEPS: Step[] = [
  BASE_STEPS[0],
  BASE_STEPS[1],
  BASE_STEPS[2],
  BASE_STEPS[3],
  { id: 'scan', kind: 'Script', mark: '$', state: 'Completed', note: '1 min 40 s', summary: 'Finished with no issues.', x: 0, y: 528, h: 88 },
  {
    id: 'delay',
    kind: 'Wait',
    mark: '◷',
    state: 'WaitingTimer',
    summary: 'Waits for a 15-minute timer before publishing.',
    waitFor: '15 min timer',
    deadline: '2026-01-15T17:35:00Z',
    x: 224,
    y: 528,
    h: 100,
  },
  {
    id: 'signed',
    kind: 'Wait',
    mark: '◷',
    state: 'WaitingEvent',
    summary: 'Waits for the signing service to emit release.signed.',
    waitFor: 'event release.signed',
    deadline: '2026-01-15T18:00:00Z',
    x: 448,
    y: 528,
    h: 100,
  },
  BASE_STEPS[7],
  BASE_STEPS[8],
]

const DISCONNECTED_STEPS: Step[] = BASE_STEPS.map((step) =>
  step.id === 'checks' || step.id === 'scan'
    ? { ...step, state: 'Unknown', summary: 'Was running before the connection dropped. Current state is unconfirmed.' }
    : step,
)

const ROUTES = [
  { rule: 'if tests fail', to: 'fix', result: 'Taken on visit 1', now: 'Not taken', why: '0 tests failed, so the condition is false.' },
  { rule: 'else if a release tag', to: 'stable', result: 'Not taken', now: 'Not taken', why: 'The ref is a branch, not a tag.' },
  { rule: 'else if main', to: 'checks', result: 'Taken', now: 'Matched', why: 'The ref is the main branch.' },
  { rule: 'else', to: 'draft', result: 'Not evaluated', now: 'Not evaluated', why: 'Route 3 matched first.' },
]

const VISIT_1_ROUTES = [
  { rule: 'if tests fail', to: 'fix', now: 'Matched', why: '2 tests failed, so the condition is true.' },
  { rule: 'else if a release tag', to: 'stable', now: 'Not evaluated', why: 'Route 1 matched first.' },
  { rule: 'else if main', to: 'checks', now: 'Not evaluated', why: 'Route 1 matched first.' },
  { rule: 'else', to: 'draft', now: 'Not evaluated', why: 'Route 1 matched first.' },
]

// Each wire: from, to, points, label, label position, taken, and optional unconfirmed flag.
const BASE_WIRES: readonly Wire[] = [
  ['test', 'route', '316,96 316,120', '', 0, 0, true],
  ['route', 'fix', '224,164 184,164', 'if', 204, 152, true],
  ['fix', 'test', '92,120 92,52 224,52', '↩ visit 2 of 3', 154, 40, true],
  ['route', 'stable', '408,196 540,196 540,404', 'else if', 474, 184, false],
  ['route', 'checks', '316,368 316,404', 'else if', 350, 386, true],
  ['route', 'draft', '224,276 92,276 92,404', 'else', 158, 264, false],
  ['checks', 'scan', '272,492 272,510 92,510 92,528', '', 0, 0, true],
  ['checks', 'notes', '316,492 316,528', '', 0, 0, true],
  ['checks', 'approve', '360,492 360,510 540,510 540,528', '', 0, 0, true],
]

const WAITING_WIRES: readonly Wire[] = BASE_WIRES.map((wire) =>
  wire[1] === 'notes'
    ? [wire[0], 'delay', wire[2], wire[3], wire[4], wire[5], wire[6]]
    : wire[1] === 'approve'
      ? [wire[0], 'signed', wire[2], wire[3], wire[4], wire[5], wire[6]]
      : wire,
)

const DISCONNECTED_WIRES: readonly Wire[] = BASE_WIRES.map((wire) =>
  wire[0] === 'checks' ? [wire[0], wire[1], wire[2], wire[3], wire[4], wire[5], false, true] : wire,
)

// Where a new target of a route would draw its preview wire from route.
const PREVIEWS: Record<string, { points: string; x: number; y: number }> = {
  checks: { points: '352,368 352,404', x: 388, y: 386 },
  draft: { points: '272,368 272,390 140,390 140,404', x: 206, y: 379 },
  stable: { points: '408,330 516,330 516,404', x: 462, y: 318 },
  fix: { points: '224,240 140,240 140,208', x: 182, y: 228 },
}

const TARGET_OPTIONS = ['checks', 'draft', 'stable', 'fix']

const Arrow = ({ id, color }: { id: string; color: string }) => (
  <marker id={id} markerUnits="userSpaceOnUse" markerWidth="9" markerHeight="9" refX="9" refY="4.5" orient="auto">
    <path d="M0 0L9 4.5L0 9Z" fill={color} />
  </marker>
)

// Two rails beside a wire, with canvas between, so selection leaves the state of the line in view.
const Rails = ({ points }: { points: string }) => (
  <>
    <polyline className="rails" points={points} />
    <polyline className="gap" points={points} />
  </>
)

function StepNote({ step }: { step: Step }) {
  if (step.deadline) return <>until <Time iso={step.deadline} /></>
  return <>{step.note}</>
}

function Status({ step }: { step: Step }) {
  if (step.state === 'Completed') return <StateChip state="Ended">Completed</StateChip>
  if (step.state === 'Failed') return <StateChip state="Watch">Failed</StateChip>
  if (step.state === 'Waiting') return <StateChip state="Decision">Approve or reject</StateChip>
  if (step.state === 'WaitingTimer') return <span><span aria-hidden>◷</span> Waiting · 15 min timer</span>
  if (step.state === 'WaitingEvent') return <span><span aria-hidden>◷</span> Waiting · release.signed</span>
  if (step.state === 'Unknown') return <StateChip state="Unknown" />
  if (step.state === 'Running') return <span><span aria-hidden>●</span> Running</span>
  return <span className="quiet">Skipped</span>
}

function Canvas({
  steps,
  wires,
  edit,
  waiting,
  selection,
  onSelect,
  targets,
}: {
  steps: Step[]
  wires: readonly Wire[]
  edit: boolean
  waiting: boolean
  selection: Selection
  onSelect: (next: Selection) => void
  targets: Record<string, string>
}) {
  const selectedStep = selection?.kind === 'step' ? selection.id : undefined
  const selectedRoute = selection?.kind === 'route' ? selection.to : undefined
  const previewRoute = selectedRoute ?? 'checks'
  const previewTarget = targets[previewRoute] ?? previewRoute
  const preview = edit && previewTarget !== previewRoute ? PREVIEWS[previewTarget] : undefined
  // Where the canvas is short, it starts at the selection, as a fit to it would. In editing, at the change.
  // The callback stays the same, so a later render keeps the place that a reader scrolled to.
  const start = useCallback((box: HTMLDivElement | null) => {
    box?.scrollTo((box.scrollWidth - box.clientWidth) / 2, waiting ? 360 : edit ? 280 : 112)
  }, [edit, waiting])
  return (
    <div className="scroll" role="region" aria-label={edit ? 'Definition graph' : 'Run graph'} tabIndex={0} ref={start}>
      <div className="canvas">
        <svg width="632" height="636">
          <defs>
            <Arrow id="strong" color="var(--afakt-color-fg-default)" />
            <Arrow id="muted" color="var(--afakt-color-fg-muted)" />
            <Arrow id="preview" color="var(--afakt-color-border-focus)" />
          </defs>
          {wires.map(([from, to, points, label, x, y, taken, unconfirmed]) => {
            const selected = from === 'route' && to === selectedRoute
            const heavy = taken && !edit && !unconfirmed
            const segmentState = unconfirmed ? 'Unconfirmed' : heavy ? 'Traversed' : 'Possible'
            const marker = heavy ? 'strong' : 'muted'
            return (
              <g key={from + to}>
                {selected && <Rails points={points} />}
                {unconfirmed && !label ? (
                  <g className="route-connector" data-state="Unconfirmed">
                    <polyline points={points} markerEnd={`url(#${marker})`} />
                  </g>
                ) : (
                  <ConnectorSegment geometry={{ points, x, y }} state={segmentState} label="" marker={marker} />
                )}
                {label && (
                  <g className="route-connector" data-state={segmentState}>
                    {/* A longer label sits farther from its wire. A definition has no visits. */}
                    <Annotation x={selected && to === 'checks' ? 406 : x} y={y}>
                      {selected ? `✓ Selected · ${label}` : edit && from === 'fix' ? '↩ loop' : label}
                    </Annotation>
                  </g>
                )}
              </g>
            )
          })}
          {preview && (
            <g className="preview">
              <polyline points={preview.points} markerEnd="url(#preview)" />
              <text x={preview.x} y={preview.y} textAnchor="middle" dominantBaseline="central">Preview</text>
            </g>
          )}
        </svg>
        {steps.map((step) => {
          const stepSelected = step.id === selectedStep
          const nodeClass = `node${stepSelected ? ' selected' : ''}${!edit && step.state === 'Failed' ? ' failed' : ''}${!edit && step.state === 'Unknown' ? ' unknown' : ''}`
          const nodeStyle = { left: step.x, top: step.y, minHeight: step.h }
          const header = (
            <>
              <span className="quiet">
                <span aria-hidden>{step.mark}</span> {step.kind}
                {stepSelected && <> · <span aria-hidden>✓</span> Selected</>}
              </span>
              <span className="pairing">
                <strong>{step.id}</strong>
                {!edit && (step.note || step.deadline) && (
                  <span className="quiet"><StepNote step={step} /></span>
                )}
              </span>
              {!edit && <Status step={step} />}
            </>
          )
          if (step.id === 'route') {
            return (
              <div key={step.id} className={nodeClass} style={nodeStyle}>
                <button
                  type="button"
                  className="node-head"
                  aria-pressed={stepSelected}
                  onClick={() => onSelect({ kind: 'step', id: step.id })}
                >
                  {header}
                </button>
                <ol>
                  {ROUTES.map((route) => {
                    const routeSelected = route.to === selectedRoute
                    const next = targets[route.to] ?? route.to
                    return (
                      <li key={route.to}>
                        <button
                          type="button"
                          className="node-route"
                          aria-pressed={routeSelected}
                          onClick={() => onSelect({ kind: 'route', to: route.to })}
                        >
                          <span>{route.rule}</span>
                          <span className="quiet">
                            {edit
                              ? `→ ${route.to}${next !== route.to ? ` · Preview: ${next}` : ''}`
                              : route.result}
                            {routeSelected && <> · <span aria-hidden>✓</span> Selected</>}
                          </span>
                        </button>
                      </li>
                    )
                  })}
                </ol>
              </div>
            )
          }
          return (
            <button
              key={step.id}
              type="button"
              className={nodeClass}
              style={nodeStyle}
              aria-pressed={stepSelected}
              onClick={() => onSelect({ kind: 'step', id: step.id })}
            >
              {header}
            </button>
          )
        })}
      </div>
    </div>
  )
}

const Line = ({ taken, selected, preview, unconfirmed }: { taken?: boolean; selected?: boolean; preview?: boolean; unconfirmed?: boolean }) => (
  <svg width="40" height="16" aria-hidden>
    {selected && <Rails points="0,8 40,8" />}
    <g className={preview ? 'preview' : 'route-connector'} data-state={unconfirmed ? 'Unconfirmed' : taken ? 'Traversed' : 'Possible'}>
      <polyline points="0,8 40,8" />
    </g>
  </svg>
)

// A definition has no taken routes, and it shows the preview of a change.
const Key = ({ edit, disconnected, hasRouteSelection }: { edit: boolean; disconnected: boolean; hasRouteSelection: boolean }) => (
  <ul className="key" aria-label="Key">
    {!edit && <li><Line taken /> Taken</li>}
    <li><Line /> {edit ? 'Route' : 'Not taken or not evaluated'}</li>
    {disconnected && <li><Line unconfirmed /> Unconfirmed</li>}
    {hasRouteSelection && <li><Line taken={!edit} selected /> {edit ? 'Selected route' : 'Selected, and taken'}</li>}
    {edit && <li><Line preview /> Preview of the change</li>}
    <li>↩ Loop back</li>
  </ul>
)

// What a phone shows in place of the canvas, and what desktop shows when layout fails.
function StepList({
  steps,
  edit,
  selection,
  onSelect,
  targets,
  alwaysVisible = false,
}: {
  steps: Step[]
  edit: boolean
  selection: Selection
  onSelect: (next: Selection) => void
  targets: Record<string, string>
  alwaysVisible?: boolean
}) {
  return (
    <ol
      className={`list${alwaysVisible ? ' list-always' : ''}`}
      aria-label={edit ? 'Steps of the definition, in order' : 'Steps of the run, in order'}
    >
      {steps.map((step) => {
        const stepSelected = selection?.kind === 'step' && selection.id === step.id
        return (
          <li key={step.id}>
            <button
              type="button"
              className="row-btn"
              aria-pressed={stepSelected}
              onClick={() => onSelect({ kind: 'step', id: step.id })}
            >
              <span className="pairing">
                <strong>{step.id}</strong>
                <span className="quiet">
                  {step.kind}
                  {!edit && (step.note || step.deadline) && <> · <StepNote step={step} /></>}
                  {edit && step.id === 'fix' && ' · ↩ Loop back to test'}
                  {stepSelected && <> · <span aria-hidden>✓</span> Selected</>}
                </span>
              </span>
              {!edit && <Status step={step} />}
            </button>
            {step.id === 'route' && (
              <ul className="route-list" aria-label="Routes of route">
                {ROUTES.map((route) => {
                  const routeSelected = selection?.kind === 'route' && selection.to === route.to
                  const next = targets[route.to] ?? route.to
                  return (
                    <li key={route.to}>
                      <button
                        type="button"
                        className="row-btn route-btn"
                        aria-pressed={routeSelected}
                        onClick={() => onSelect({ kind: 'route', to: route.to })}
                      >
                        <span>
                          {route.rule} → {route.to}
                          {!edit && `: ${route.result}`}
                          {routeSelected && <> · <span aria-hidden>✓</span> Selected</>}
                          {edit && next !== route.to && ` · Preview: ${next}`}
                        </span>
                      </button>
                    </li>
                  )
                })}
              </ul>
            )}
          </li>
        )
      })}
    </ol>
  )
}

function RouteStepInspector() {
  const [visit, setVisit] = useState<1 | 2>(2)
  const routeList = visit === 2 ? ROUTES : VISIT_1_ROUTES
  return (
    <div className="inspector">
      <h2>route · Decision</h2>
      <h3>Visits</h3>
      <StructuredList
        label="Visits of route"
        items={[
          {
            id: '2',
            label: 'Visit 2',
            value: visit === 2 ? '✓ Shown' : <Button onClick={() => setVisit(2)}>Show visit 2</Button>,
            detail: 'Took else if main',
          },
          {
            id: '1',
            label: 'Visit 1',
            value: visit === 1 ? '✓ Shown' : <Button onClick={() => setVisit(1)}>Show visit 1</Button>,
            detail: 'Took if tests fail',
          },
        ]}
      />
      <h3>Routes on visit {visit}</h3>
      <StructuredList
        label="Why each route matched or didn’t"
        items={routeList.map((route, i) => ({ id: route.to, label: `${i + 1}. ${route.rule}`, value: route.now, detail: route.why }))}
      />
      <h3>Values read</h3>
      <StructuredList
        label={`Values read on visit ${visit}`}
        items={[
          { id: 'failed', label: 'failed', value: visit === 2 ? '0' : '2', detail: `From test, visit ${visit}` },
          { id: 'ref', label: 'ref', value: 'refs/heads/main', detail: 'From the trigger' },
        ]}
      />
      <h3>Output of test</h3>
      <CodeBlock code={visit === 2 ? '{\n  "passed": 412,\n  "failed": 0\n}' : '{\n  "passed": 410,\n  "failed": 2\n}'} />
    </div>
  )
}

function StepInspector({ step }: { step: Step }) {
  if (step.id === 'route') return <RouteStepInspector />
  if (step.state === 'WaitingTimer' || step.state === 'WaitingEvent') {
    return (
      <div className="inspector">
        <h2>{step.id} · {step.kind}</h2>
        <Countdown remaining={secondsUntil(step.deadline)} held={false}>
          <p>{step.summary}</p>
        </Countdown>
        <h3>Wait details</h3>
        <StructuredList
          label={`Wait details of ${step.id}`}
          items={[
            { id: 'for', label: 'Waiting for', value: step.waitFor ?? '' },
            { id: 'deadline', label: 'Deadline', value: step.deadline ? <Time iso={step.deadline} /> : '' },
          ]}
        />
      </div>
    )
  }
  return (
    <div className="inspector">
      <h2>{step.id} · {step.kind}</h2>
      <div><Status step={step} /></div>
      <p>{step.summary}</p>
      <StructuredList
        label={`Details of ${step.id}`}
        items={[
          { id: 'kind', label: 'Kind', value: step.kind },
          ...(step.note ? [{ id: 'note', label: 'Progress', value: step.note }] : []),
        ]}
      />
      {step.id === 'test' && (
        <>
          <h3>Output of test</h3>
          <CodeBlock code={'{\n  "passed": 412,\n  "failed": 0\n}'} />
        </>
      )}
    </div>
  )
}

function RouteInspector({ to }: { to: string }) {
  const index = ROUTES.findIndex((route) => route.to === to)
  const route = ROUTES[index] ?? ROUTES[2]
  return (
    <div className="inspector">
      <h2>Route {index + 1} of route</h2>
      <StructuredList
        label={`Details of route ${index + 1}`}
        items={[
          { id: 'rule', label: 'Condition', value: route.rule },
          { id: 'to', label: 'Target', value: route.to },
          { id: 'now', label: 'On visit 2', value: route.now, detail: route.why },
          { id: 'history', label: 'Across visits', value: route.result },
        ]}
      />
    </div>
  )
}

function StepEditor({ step }: { step: Step }) {
  return (
    <div className="inspector">
      <h2>{step.id} · {step.kind}</h2>
      <StructuredList
        label={`Definition of ${step.id}`}
        items={[
          { id: 'id', label: 'Step ID', value: step.id },
          { id: 'kind', label: 'Kind', value: step.kind },
          ...(step.id === 'fix' ? [{ id: 'loop', label: 'Loops to', value: 'test' }] : []),
        ]}
      />
      <p className="quiet">Choose a route under route to change its target.</p>
    </div>
  )
}

function Change({
  to,
  target,
  setTarget,
}: {
  to: string
  target: string
  setTarget: (target: string) => void
}) {
  const index = ROUTES.findIndex((route) => route.to === to)
  const route = ROUTES[index] ?? ROUTES[2]
  const same = target === route.to
  const impact = route.to === 'checks'
    ? `Route ${index + 1} goes to ${target} in place of checks. No route reaches checks, scan, notes, or approve.`
    : `Route ${index + 1} goes to ${target} in place of ${route.to}.`
  return (
    <div className="inspector change">
      <div>
        <h2>Route {index + 1} of route</h2>
        <Label className="rx-label field">
          <span>Target of {route.rule}</span>
          <Select label={`Target of ${route.rule}`} options={TARGET_OPTIONS} value={target} onValueChange={setTarget} />
        </Label>
      </div>
      <div>
        <h3>Preview of the change</h3>
        <p role="status">{same ? 'No change.' : impact}</p>
        <div className="pairing">
          <Button primary disabled={same}>Validate and apply</Button>
          <Button disabled={same} onClick={() => setTarget(route.to)}>Dismiss</Button>
        </div>
      </div>
    </div>
  )
}

// The width where `run.mockup.css` shows the list in place of the canvas.
const NARROW_QUERY = '(max-width: 40rem)'
let narrowMedia: MediaQueryList | null = null
let focusBeforeResize: Element | null = null

function getNarrowMedia() {
  if (typeof window === 'undefined') return null
  narrowMedia ??= window.matchMedia(NARROW_QUERY)
  return narrowMedia
}

function subscribeNarrow(changed: () => void) {
  const query = getNarrowMedia()
  if (!query) return () => {}
  const onChange = () => {
    focusBeforeResize = document.activeElement
    changed()
  }
  query.addEventListener('change', onChange)
  return () => query.removeEventListener('change', onChange)
}

function getNarrowSnapshot() {
  return getNarrowMedia()?.matches ?? false
}

function getNarrowServerSnapshot() {
  return false
}

function useNarrow() {
  return useSyncExternalStore(subscribeNarrow, getNarrowSnapshot, getNarrowServerSnapshot)
}

function initialSelection(state: string | null): Selection {
  if (state === 'inspect') return { kind: 'step', id: 'route' }
  if (state === 'waiting') return { kind: 'step', id: 'delay' }
  // The frame without a state shows a selected route, and editing starts with a change to that route.
  if (state === null || state === 'edit') return { kind: 'route', to: 'checks' }
  return null
}

export default function Run() {
  const state = new URLSearchParams(window.location.search).get('state')
  const edit = state === 'edit'
  const waiting = state === 'waiting'
  const disconnected = state === 'disconnected'
  const layoutFailed = state === 'layout-failed'
  const [selection, setSelection] = useState<Selection>(() => initialSelection(state))
  const [announcement, setAnnouncement] = useState('')
  const [targets, setTargets] = useState<Record<string, string>>({ checks: 'draft' })
  const narrow = useNarrow()
  const workRef = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const focused = focusBeforeResize
    focusBeforeResize = null
    if (focused instanceof HTMLElement && workRef.current?.contains(focused) && document.activeElement !== focused) {
      focused.focus({ preventScroll: true })
    }
  }, [narrow])

  const steps = waiting ? WAITING_STEPS : disconnected ? DISCONNECTED_STEPS : BASE_STEPS
  const wires = waiting ? WAITING_WIRES : disconnected ? DISCONNECTED_WIRES : BASE_WIRES
  const panelOpen = selection !== null
  const setRouteTarget = (to: string, next: string) => setTargets((prev) => ({ ...prev, [to]: next }))
  const selectItem = (next: Selection) => {
    setSelection(next)
    if (!next) {
      setAnnouncement('')
    } else if (next.kind === 'step') {
      const step = steps.find((item) => item.id === next.id)
      setAnnouncement(step ? `Selected ${step.id}, ${step.kind}.` : `Selected ${next.id}.`)
    } else {
      const index = ROUTES.findIndex((route) => route.to === next.to)
      setAnnouncement(`Selected route ${index + 1} of route.`)
    }
  }

  const renderPanelContent = () => {
    if (!selection) return null
    if (edit) {
      if (selection.kind === 'route') {
        return (
          <Change
            to={selection.to}
            target={targets[selection.to] ?? selection.to}
            setTarget={(next) => setRouteTarget(selection.to, next)}
          />
        )
      }
      const step = steps.find((item) => item.id === selection.id) ?? steps[0]
      return <StepEditor step={step} />
    }
    if (selection.kind === 'route') return <RouteInspector to={selection.to} />
    const step = steps.find((item) => item.id === selection.id) ?? steps[0]
    return <StepInspector step={step} />
  }

  // The panel comes first where the list shows, for the eye and the keyboard.
  // Stable keys keep the panel mounted across the 40rem breakpoint.
  const panel = panelOpen ? <SidePanel key="panel">{renderPanelContent()}</SidePanel> : null

  const graphView = layoutFailed ? (
    <div className="stack">
      <section className="fault" aria-labelledby="layout-fault">
        <div className="heading">
          <h2 id="layout-fault">Graph layout</h2>
          <StateChip state="Watch">Layout failed</StateChip>
        </div>
        <p>Automatic layout couldn’t place the graph. Read and inspect the run from the ordered list below.</p>
        <div className="pairing">
          <Button>Retry layout</Button>
        </div>
      </section>
      <StepList steps={steps} edit={false} selection={selection} onSelect={selectItem} targets={targets} alwaysVisible />
    </div>
  ) : (
    <>
      <Key edit={edit} disconnected={disconnected} hasRouteSelection={selection?.kind === 'route'} />
      <Canvas steps={steps} wires={wires} edit={edit} waiting={waiting} selection={selection} onSelect={selectItem} targets={targets} />
      <StepList steps={steps} edit={edit} selection={selection} onSelect={selectItem} targets={targets} />
    </>
  )

  const main = disconnected ? (
    <section key="main" className="old" aria-labelledby="stale-heading">
      <div className="heading">
        <h2 id="stale-heading">Last known run state</h2>
        <StateChip state="Unknown" />
      </div>
      <p><QualityMark quality="Stale" /> · Stream lost since <Time iso={AS_OF} />. Active steps and routes may have changed.</p>
      {graphView}
    </section>
  ) : (
    <div key="main">{graphView}</div>
  )

  const pendingCount = ROUTES.filter((route) => (targets[route.to] ?? route.to) !== route.to).length
  const headerLine = edit ? (
    pendingCount === 0
      ? 'Editing · no pending changes'
      : pendingCount === 1
        ? 'Editing · 1 change to look at'
        : `Editing · ${pendingCount} changes to look at`
  ) : disconnected ? (
    <><QualityMark quality="Stale" /> · Disconnected · showing last known state</>
  ) : layoutFailed ? (
    'Live · Running · layout failed, showing ordered list'
  ) : waiting ? (
    'Live · Running · delay waits for a timer · signed waits for an event'
  ) : (
    'Live · Running · approve waits for you · notes failed'
  )

  return (
    <AppShell>
      <AppShellHeader>
        <strong>afakt</strong>
      </AppShellHeader>
      <AppShellContent>
        <PageHeader
          title={edit ? 'Release build definition' : 'Release build'}
          action={disconnected ? <Button>Reconnect</Button> : undefined}
          asOf={edit ? undefined : AS_OF}
        >
          {headerLine}
        </PageHeader>
        <div className="sr-only" aria-live="polite">{announcement}</div>
        <div ref={workRef} className={`work${panelOpen ? ' split' : ''}${edit ? ' edit' : ''}`}>
          {narrow ? [panel, main] : [main, panel]}
        </div>
      </AppShellContent>
    </AppShell>
  )
}

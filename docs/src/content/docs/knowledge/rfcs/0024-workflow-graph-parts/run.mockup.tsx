// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A run of a workflow with invented data. The canvas is a stand-in with fixed positions.
import { AppShell, AppShellContent, AppShellHeader } from '@afakt/ui/AppShell'
import { Button } from '@afakt/ui/Button'
import { CodeBlock } from '@afakt/ui/CodeBlock'
import { Label } from '@afakt/ui/Label'
import { PageHeader } from '@afakt/ui/PageHeader'
import { Select } from '@afakt/ui/Select'
import { SidePanel } from '@afakt/ui/SidePanel'
import { StateChip } from '@afakt/ui/StateChip'
import { StructuredList } from '@afakt/ui/StructuredList'
import { Annotation, ConnectorSegment } from '@afakt/ui/line-overview/primitives.tsx'
import '@afakt/ui/styles.css'
import { useCallback, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'
import './run.mockup.css'

type State = 'Completed' | 'Running' | 'Waiting' | 'Failed' | 'Skipped'
type Step = { id: string; kind: string; mark: string; state: State; note?: string; x: number; y: number; h: number }

// In the order that the run reached them. The last two weren't reached.
const STEPS: Step[] = [
  { id: 'test', kind: 'Script', mark: '$', state: 'Completed', note: 'visit 2 of 3', x: 224, y: 8, h: 88 },
  { id: 'route', kind: 'Decision', mark: '⋔', state: 'Completed', note: 'visit 2', x: 224, y: 120, h: 248 },
  { id: 'fix', kind: 'Agent', mark: '✳', state: 'Completed', note: 'visit 1', x: 0, y: 120, h: 88 },
  { id: 'checks', kind: 'Parallel', mark: '‖', state: 'Running', note: '3 branches', x: 224, y: 404, h: 88 },
  { id: 'scan', kind: 'Script', mark: '$', state: 'Running', note: '1 min 40 s', x: 0, y: 528, h: 88 },
  { id: 'notes', kind: 'Agent', mark: '✳', state: 'Failed', note: 'no answer', x: 224, y: 528, h: 88 },
  { id: 'approve', kind: 'Approval', mark: '@', state: 'Waiting', note: 'by 18:00', x: 448, y: 528, h: 88 },
  { id: 'draft', kind: 'Script', mark: '$', state: 'Skipped', x: 0, y: 404, h: 88 },
  { id: 'stable', kind: 'Script', mark: '$', state: 'Skipped', x: 448, y: 404, h: 88 },
]

const ROUTES = [
  { rule: 'if tests fail', to: 'fix', result: 'Taken on visit 1', now: 'Not taken', why: '0 tests failed, so the condition is false.' },
  { rule: 'else if a release tag', to: 'stable', result: 'Not taken', now: 'Not taken', why: 'The ref is a branch, not a tag.' },
  { rule: 'else if main', to: 'checks', result: 'Taken', now: 'Matched', why: 'The ref is the main branch.' },
  { rule: 'else', to: 'draft', result: 'Not evaluated', now: 'Not evaluated', why: 'Route 3 matched first.' },
]

// Each wire: from, to, points, label, label position, and whether the run took it.
const WIRES = [
  ['test', 'route', '316,96 316,120', '', 0, 0, true],
  ['route', 'fix', '224,164 184,164', 'if', 204, 152, true],
  ['fix', 'test', '92,120 92,52 224,52', '↩ visit 2 of 3', 154, 40, true],
  ['route', 'stable', '408,196 540,196 540,404', 'else if', 474, 184, false],
  ['route', 'checks', '316,368 316,404', 'else if', 350, 386, true],
  ['route', 'draft', '224,276 92,276 92,404', 'else', 158, 264, false],
  ['checks', 'scan', '272,492 272,510 92,510 92,528', '', 0, 0, true],
  ['checks', 'notes', '316,492 316,528', '', 0, 0, true],
  ['checks', 'approve', '360,492 360,510 540,510 540,528', '', 0, 0, true],
] as const

// Where a new target of route 3 would draw its wire.
const PREVIEWS: Record<string, { points: string; x: number; y: number }> = {
  draft: { points: '272,368 272,390 140,390 140,404', x: 206, y: 379 },
  stable: { points: '408,330 516,330 516,404', x: 462, y: 318 },
}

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

function Status({ step }: { step: Step }) {
  if (step.state === 'Completed') return <StateChip state="Ended">Completed</StateChip>
  if (step.state === 'Failed') return <StateChip state="Watch">Failed</StateChip>
  if (step.state === 'Waiting') return <StateChip state="Decision">Approve or reject</StateChip>
  if (step.state === 'Running') return <span>● Running</span>
  return <span className="quiet">Skipped</span>
}

function Canvas({ edit, node, target }: { edit: boolean; node?: string | undefined; target: string }) {
  const preview = edit ? PREVIEWS[target] : undefined
  // Where the canvas is short, it starts at the selection, as a fit to it would. In editing, at the change.
  // The callback stays the same, so a later render keeps the place that a reader scrolled to.
  const start = useCallback((box: HTMLDivElement | null) => {
    box?.scrollTo((box.scrollWidth - box.clientWidth) / 2, edit ? 280 : 112)
  }, [edit])
  return (
    <div className="scroll" role="region" aria-label={edit ? 'Definition graph' : 'Run graph'} tabIndex={0} ref={start}>
      <div className="canvas">
        <svg width="632" height="636">
          <defs>
            <Arrow id="strong" color="var(--afakt-color-fg-default)" />
            <Arrow id="muted" color="var(--afakt-color-fg-muted)" />
            <Arrow id="preview" color="var(--afakt-color-border-focus)" />
          </defs>
          {WIRES.map(([from, to, points, label, x, y, taken]) => {
            const selected = !node && from === 'route' && to === 'checks'
            const heavy = taken && !edit
            return (
              <g key={from + to}>
                {selected && <Rails points={points} />}
                <ConnectorSegment geometry={{ points, x, y }} state={heavy ? 'Traversed' : 'Possible'} label="" marker={heavy ? 'strong' : 'muted'} />
                <g className="route-connector" data-state={heavy ? 'Traversed' : 'Possible'}>
                  {/* A longer label sits farther from its wire. A definition has no visits. */}
                  <Annotation x={selected ? 406 : x} y={y}>{selected ? `✓ Selected · ${label}` : edit && from === 'fix' ? '↩ loop' : label}</Annotation>
                </g>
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
        {STEPS.map((step) => (
          <div
            key={step.id}
            className={`node${step.id === node ? ' selected' : ''}${!edit && step.state === 'Failed' ? ' failed' : ''}`}
            style={{ left: step.x, top: step.y, height: step.h }}
          >
            <span className="quiet">
              <span aria-hidden>{step.mark}</span> {step.kind}{step.id === node && ' · ✓ Selected'}
            </span>
            <span className="pairing">
              <strong>{step.id}</strong>
              {!edit && step.note && <span className="quiet">{step.note}</span>}
            </span>
            {!edit && <Status step={step} />}
            {step.id === 'route' && (
              <ol>
                {ROUTES.map((route) => (
                  <li key={route.to}>
                    {route.rule}
                    <span className="quiet">
                      {edit
                        ? `→ ${route.to}${route.to === 'checks' && target !== 'checks' ? ` · Preview: ${target}` : ''}`
                        : route.result}
                    </span>
                  </li>
                ))}
              </ol>
            )}
          </div>
        ))}
      </div>
    </div>
  )
}

const Line = ({ taken, selected, preview }: { taken?: boolean; selected?: boolean; preview?: boolean }) => (
  <svg width="40" height="16" aria-hidden>
    {selected && <Rails points="0,8 40,8" />}
    <g className={preview ? 'preview' : 'route-connector'} data-state={taken ? 'Traversed' : 'Possible'}>
      <polyline points="0,8 40,8" />
    </g>
  </svg>
)

// A definition has no taken routes, and it shows the preview of a change.
const Key = ({ edit, node }: { edit: boolean; node?: string | undefined }) => (
  <ul className="key" aria-label="Key">
    {!edit && <li><Line taken /> Taken</li>}
    <li><Line /> {edit ? 'Route' : 'Not taken or not evaluated'}</li>
    {!node && <li><Line taken={!edit} selected /> {edit ? 'Selected route' : 'Selected, and taken'}</li>}
    {edit && <li><Line preview /> Preview of the change</li>}
    <li>↩ Loop back</li>
  </ul>
)

// What a phone shows in place of the canvas. A definition has no state of a run.
const StepList = ({ edit, node, target }: { edit: boolean; node?: string | undefined; target: string }) => (
  <ol className="list" aria-label={edit ? 'Steps of the definition, in order' : 'Steps of the run, in order'}>
    {STEPS.map((step) => (
      <li key={step.id}>
        <span className="pairing">
          <strong>{step.id}</strong>
          <span className="quiet">
            {step.kind}{!edit && step.note && ` · ${step.note}`}{edit && step.id === 'fix' && ' · ↩ Loop back to test'}{step.id === node && ' · ✓ Selected'}
          </span>
        </span>
        {!edit && <Status step={step} />}
        {step.id === 'route' && (
          <ul>
            {ROUTES.map((route) => (
              <li key={route.to}>
                {route.rule} → {route.to}{!edit && `: ${route.result}`}
                {!node && route.to === 'checks' && ' · ✓ Selected'}
                {edit && route.to === 'checks' && target !== 'checks' && ` · Preview: ${target}`}
              </li>
            ))}
          </ul>
        )}
      </li>
    ))}
  </ol>
)

const Inspector = () => (
  <div className="inspector">
    <h2>route · Decision</h2>
    <h3>Visits</h3>
    <StructuredList
      label="Visits of route"
      items={[
        { id: '2', label: 'Visit 2', value: '✓ Shown', detail: 'Took else if main' },
        { id: '1', label: 'Visit 1', value: <Button>Show visit 1</Button>, detail: 'Took if tests fail' },
      ]}
    />
    <h3>Routes on visit 2</h3>
    <StructuredList
      label="Why each route matched or didn’t"
      items={ROUTES.map((route, i) => ({ id: route.to, label: `${i + 1}. ${route.rule}`, value: route.now, detail: route.why }))}
    />
    <h3>Values read</h3>
    <StructuredList
      label="Values read on visit 2"
      items={[
        { id: 'failed', label: 'failed', value: '0', detail: 'From test, visit 2' },
        { id: 'ref', label: 'ref', value: 'refs/heads/main', detail: 'From the trigger' },
      ]}
    />
    <h3>Output of test</h3>
    <CodeBlock code={'{\n  "passed": 412,\n  "failed": 0\n}'} />
  </div>
)

function Change({ target, setTarget }: { target: string; setTarget: (target: string) => void }) {
  const same = target === 'checks'
  return (
    <div className="inspector change">
      <div>
        <h2>Route 3 of route</h2>
        <Label className="rx-label field">
          <span>Target of else if main</span>
          <Select label="Target of else if main" options={['checks', 'draft', 'stable']} value={target} onValueChange={setTarget} />
        </Label>
      </div>
      <div>
        <h3>Preview of the change</h3>
        <p role="status">
          {same ? 'No change.' : `Route 3 goes to ${target} in place of checks. No route reaches checks, scan, notes, or approve.`}
        </p>
        <div className="pairing">
          <Button primary disabled={same}>Validate and apply</Button>
          <Button disabled={same} onClick={() => setTarget('checks')}>Dismiss</Button>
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

export default function Run() {
  const state = new URLSearchParams(window.location.search).get('state')
  const [target, setTarget] = useState('draft')
  const edit = state === 'edit'
  const inspect = state === 'inspect'
  const narrow = useNarrow()
  const workRef = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const focused = focusBeforeResize
    focusBeforeResize = null
    if (focused instanceof HTMLElement && workRef.current?.contains(focused) && document.activeElement !== focused) {
      focused.focus({ preventScroll: true })
    }
  }, [narrow])
  // The panel comes first where the list shows, for the eye and the keyboard.
  // Stable keys keep the panel mounted across the 40rem breakpoint.
  const panel = (edit || inspect) ? (
    <SidePanel key="panel">
      {edit ? <Change target={target} setTarget={setTarget} /> : <Inspector />}
    </SidePanel>
  ) : null
  const main = (
    <div key="main">
      <Key edit={edit} node={inspect ? 'route' : undefined} />
      <Canvas edit={edit} node={inspect ? 'route' : undefined} target={target} />
      <StepList edit={edit} node={inspect ? 'route' : undefined} target={target} />
    </div>
  )
  return (
    <AppShell>
      <AppShellHeader>
        <strong>afakt</strong>
      </AppShellHeader>
      <AppShellContent>
        <PageHeader title={edit ? 'Release build definition' : 'Release build'} asOf={edit ? undefined : '2026-01-15T17:20:00Z'}>
          {edit ? 'Editing · 1 change to look at' : 'Running · approve waits for you · notes failed'}
        </PageHeader>
        <div ref={workRef} className={`work${edit || inspect ? ' split' : ''}${edit ? ' edit' : ''}`}>
          {narrow ? [panel, main] : [main, panel]}
        </div>
      </AppShellContent>
    </AppShell>
  )
}

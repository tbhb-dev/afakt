import { RecordText } from '@afakt/ui'
import React, { createContext, useContext, useState } from 'react'
import { AppShell } from '@afakt/ui'
import { AlarmBadge } from '@afakt/ui'
import { Button } from '@afakt/ui'
import { Time } from '@afakt/ui'
import { emptyResults } from './sb-c18-states-sweep'
import { incidents } from './sb-c18-states-sweep'
import { lastGood } from './sb-c18-states-sweep'
import { observed } from './sb-c18-states-sweep'
import { failures } from './sb-c49-empty-and-error-states-new-screens'
import { nextRetry } from './sb-c49-empty-and-error-states-new-screens'
import './ScreenState.css'

type State = 'Loading' | 'Empty' | 'Error' | 'StaleData' | 'PermissionDenied' | 'ReadOnly' | 'AlarmFlood'
const Scenario = createContext<{ state: State; title: string; layer: string; failure?: keyof typeof failures } | null>(null)

export function stateStory(base: object, state: State, failure?: keyof typeof failures) {
  return {
    ...(typeof base === 'function' ? { render: base } : base),
    parameters: { layout: 'fullscreen' },
    decorators: [(Story: React.ComponentType, context: { title: string }) => {
      const parts = context.title.split('/')
      const layer = parts[1]
      const title = parts[parts.length - 1]
      return <Scenario.Provider value={{ state, title, layer, failure }}><Story /></Scenario.Provider>
    }],
  }
}

export function useLocked() {
  const scenario = useContext(Scenario)
  return scenario?.state === 'StaleData' || scenario?.state === 'ReadOnly'
}

// The shell owns the active link. Keep the screen example in sync with its selection.
export function useWorkspace<Page extends string>(initial: Page, labels: Record<Page, string>) {
  const [page, open] = useState(initial)
  function navigate(event: React.MouseEvent) {
    const label = (event.target as Element).closest('nav[aria-label="Workspaces"] a')?.getAttribute('aria-label')
    const next = (Object.keys(labels) as Page[]).find(key => labels[key] === label)
    if (next) open(next)
  }
  return { page, open, navigate }
}

function Flood() {
  return <section className="screen-notice" aria-label="Alarm flood">
    <strong role="alert">Alarm flood · Production writes are failing. Switch to standby now.</strong>
    {incidents.map(({ priority, cause, affected, unit, onset, owner, action, evidence }) =>
      <div key={cause}>
        <AlarmBadge priority={priority} cause={cause} count="Unacknowledged" />
        <p className="muted">Affected {unit} <b className="affected-count">{affected}</b> · First seen <Time iso={onset} /></p>
        <p>{owner} · <RecordText>{action}</RecordText></p>
        <details><summary>Inspect {unit}</summary>{evidence}</details>
      </div>
    )}
  </section>
}

export function useScreenNotice(current: string) {
  const scenario = useContext(Scenario)
  const [recovered, recover] = useState(false)
  if (!scenario || recovered || current !== scenario.title) return null
  const { state, title, failure } = scenario
  if (state !== 'Loading' && !failure) return null
  return <>
    <h1>{title}</h1>
    <section className="screen-notice" role="status">
      {failure ? <>
        <strong><RecordText>{failures[failure][0]}</RecordText></strong>
        <span>{failures[failure][1]}</span>
        <span className="muted">Next retry <Time iso={nextRetry} date /></span>
        <Button onClick={() => recover(true)}>Retry</Button>
      </> : <>
        Reading {title.toLowerCase()}…
        <div aria-busy="true" aria-label={title} role="region">
          <div aria-hidden="true" className="screen-skeleton"><span /><span /><span /><span /></div>
        </div>
      </>}
    </section>
  </>
}

export function ScreenShell(props: React.ComponentProps<typeof AppShell>) {
  const scenario = useContext(Scenario)
  const [recovered, recover] = useState(false)
  const notice = useScreenNotice(scenario?.title ?? '')
  if (!scenario || (scenario.failure && !notice)) return <AppShell {...props} />
  if (recovered) return <Scenario.Provider value={null}><AppShell {...props} /></Scenario.Provider>
  const { state, layer } = scenario
  const title = layer === 'Factory' || !props.defaultCurrent ? scenario.title : props.defaultCurrent
  if (state === 'AlarmFlood') return (
    <AppShell {...props} counts={{ 'P1 High · Active alarms': incidents.length, Shelved: 0, 'Suppressed by design': 0, 'Out of service': 0, Disabled: 0 }}>
      <Flood />
      {props.children}
    </AppShell>
  )
  const snapshot = state === 'StaleData' || state === 'ReadOnly'
  return (
    <AppShell {...props} showHeading={snapshot && props.showHeading !== false}>
      {!snapshot && <>
        <div className="eyebrow">{layer} / {layer === 'Products' && notice ? 'Factory' : 'Sky Route'}</div>
        {!notice && <h1>{title}</h1>}
      </>}
      {notice ?? <section className="screen-notice" role="status">
        {state === 'Empty' && <>
          {emptyResults[title]}
          <span className="muted">Checked <Time iso={observed} date /></span>
        </>}
        {state === 'Error' && <>
          <strong>Unknown · {layer} service unreachable</strong>
          <span>Last successful read <Time iso={lastGood} date /></span>
          <Button onClick={() => recover(true)}>Retry</Button>
        </>}
        {state === 'PermissionDenied' && <>
          <strong>Permission denied</strong>
          Ask a workspace administrator for access to {title.toLowerCase()} in Sky Route.
        </>}
        {state === 'StaleData' && <>
          <strong><RecordText>Stale data · 12 minutes old</RecordText></strong>
          <span>Last successful read <Time iso={lastGood} date />. Changes are locked until refresh.</span>
          <Button onClick={() => recover(true)}>Refresh</Button>
        </>}
        {state === 'ReadOnly' && <>
          <strong>Read-only · Your workspace role allows viewing and copying only.</strong>
          <span>{layer} · Observed <Time iso={observed} date /></span>
        </>}
      </section>}
      {snapshot && props.children}
    </AppShell>
  )
}

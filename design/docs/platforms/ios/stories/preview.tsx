import { SbC01VizLibsSnapshots as snapshots } from '@afakt/fixtures'
import React, { useRef, useState } from 'react'
import { AppShell } from '@afakt/ui'
import { RunListRow } from '@afakt/views'
import { Metro } from '@afakt/ui'
import { Button } from '@afakt/ui'
import { AlarmBadge } from '@afakt/ui'
import { Time } from '@afakt/ui'
import { SbC16IosCounts as counts, SbC16IosIncident as incident, SbC16IosRefreshed as refreshed, SbC16IosRuns as runs, SbC16IosSimulator as simulator } from '@afakt/fixtures'
import './preview.css'

type Page = 'session' | 'shell' | 'layout' | 'input' | 'live' | 'signin'

function SignIn() {
  const [step, set] = useState(0)
  return <section className="ios-card" aria-live="polite">
    <div className="eyebrow">Sky Route / iOS</div>
    <h1>{['Sign in', 'Confirm identity', 'Access confirmed', 'App locked'][step]}</h1>
    <p>{['Version supported. Continue in your browser to verify your account.',
      'Continue as Avery Diaz with the account verified in your browser?',
      'Your session is ready. The app will refresh before showing your work.',
      'Sign in again to refresh your access.'][step]}</p>
    <Button primary onClick={() => set((step + 1) % 4)}>
      {['Sign in with browser', 'Confirm account', 'Lock app', 'Return to sign-in'][step]}
    </Button>
    {step === 1 && <Button onClick={() => set(0)}>Cancel</Button>}
  </section>
}

function Live() {
  const [opened, open] = useState(false)
  return <>
    <h1>Live updates</h1>
    <section className="ios-card">
      <div className="eyebrow">Live Activity · Sky Route</div>
      <h2>Build in progress</h2>
      <p>− Running · Updated <Time iso={opened ? refreshed : runs[0].updated} /></p>
      <div className="ios-track"><strong>Launch</strong> → Author → Review</div>
    </section>
    <section className="ios-card" aria-live="polite">
      <div className="eyebrow">{opened ? 'Refreshed' : 'Lock screen notification'} · <Time iso={opened ? refreshed : runs[0].updated} /></div>
      <AlarmBadge priority={1} count="Active" cause={opened ? incident : 'Immediate attention required'} />
      <p>{opened ? 'Route downloads to the last signed release.' : 'Unlock to see incident details.'}</p>
      <Button onClick={() => open(!opened)}>{opened ? 'Lock preview' : 'Unlock and refresh'}</Button>
    </section>
  </>
}

function Workspace({ page, tablet }: { page: Page; tablet: boolean }) {
  const sheet = useRef<HTMLDialogElement>(null)
  const [index, select] = useState(0)
  const [detail, push] = useState(page === 'layout' || page === 'input')
  const [view, show] = useState(page === 'live' ? 'Notifications' : 'Factory')
  const [query, search] = useState('')
  const help = useRef<HTMLDialogElement>(null)
  const run = runs[index]
  const home = view === 'Factory' || view === 'Running'
  const open = (name: string) => { show(name); push(false) }
  const alarm = <AlarmBadge priority={1} count="Active" cause={incident} />
  const rows = runs.map((record, i) => record.title.toLowerCase().includes(query.toLowerCase()) &&
    <RunListRow key={record.id} record={record} selected={index === i} href="#proof"
      onOpen={event => { event.preventDefault(); select(i); push(true); show('Factory') }} />)
  function summary(compact: boolean) {
    return <div className="ios-summary" data-compact={compact}>
      {Object.entries(counts).map(([name, n]) => {
        const total = compact && name === 'Active alarms'
        if (compact && !n && !total) return null
        return <button key={name} className="count-item" aria-haspopup={total ? 'dialog' : undefined}
          onClick={() => {
            if (total) return sheet.current?.showModal()
            sheet.current?.close()
            open(name)
          }}>
          {total && n > 0 ? 'P1 · Active alarms' : name}<b className="count" data-zero={!n}>{n}</b>
        </button>
      })}
    </div>
  }
  return <div className="ios-work">
    {summary(!tablet)}
    {!tablet && <dialog ref={sheet} className="ios-sheet" aria-label="Factory summary">
      {summary(false)}
      <Button onClick={() => sheet.current?.close()}>Close</Button>
    </dialog>}
    <div className="ios-split" data-detail={detail} data-home={home} data-notifications={view === "Notifications"}>
      <aside>
        <h1>Factory</h1>
        <div className="ios-tools">
          {['Inbox', 'Notifications', 'Activity', 'Commands'].map(name =>
            <button key={name} onClick={() => open(name)}>{name}</button>)}
        </div>
        <h2>Running builds</h2>
        {rows}
      </aside>
      <article id="proof" key={view}>
        {home ? <>
          <button className="ios-back" onClick={() => push(false)}>‹ All builds</button>
          <div className="eyebrow">{run.relationship}</div>
          {page === 'input' && <>
            <h1>Choose a run</h1>
            <div className="ios-tools" role="group" aria-label="Build run">
              {runs.map((r, i) => <button key={r.id} aria-pressed={i === index} onClick={() => select(i)}>{r.id}</button>)}
              <Button onClick={() => help.current?.showModal()}>Stage help</Button>
            </div>
            <dialog ref={help} aria-label="Stage help">
              <h2>Build stage</h2><p>The current stop shows the last confirmed stage. Select a stop to filter queue details.</p>
              <Button onClick={() => help.current?.close()}>Close</Button>
            </dialog>
          </>}
          <section className="ios-card">
            <h2>{run.title}</h2>
            <p className="mono">{run.fields.Stage} · <Time iso={run.updated} /></p>
            <p>{run.evidence}</p>
            <details open={page === "layout"}><summary>History</summary><p>{run.history}</p></details>
          </section>
          <Metro workflow="build" updated={run.updated} snapshot={index ? simulator : snapshots.build} />
        </> : view === 'Notifications' ? <Live /> : <>
          <h1>{view}</h1>
          {view === 'Active alarms' || view === 'Inbox' ? alarm :
            view === 'Search' ? <><input type="search" aria-label="Search builds" placeholder="Search builds" value={query}
              onChange={event => search(event.target.value)} />{rows.some(Boolean) ? rows : <p>No matching builds.</p>}</> :
            view === 'Commands' ? ['Factory', 'Search', 'Activity', 'Active alarms'].map(name =>
              <Button key={name} onClick={() => open(name)}>Open {name}</Button>) :
            view === 'Activity' ? runs.map(r => <p key={r.id}><Time iso={r.updated} /> · {r.title} entered {r.fields.Stage}</p>) :
            <p>No alarms in this state.</p>}
        </>}
      </article>
    </div>
    <div className="ios-tabs" role="navigation" aria-label="Factory destinations">
      {['Factory', 'Active alarms', 'Search', 'Inbox'].map(name =>
        <button key={name} aria-current={view === name ? 'page' : undefined}
          onClick={() => { search(''); open(name) }}>{name}</button>)}
    </div>
  </div>
}

export function Preview({ page, tablet = false, children }: { page: Page; tablet?: boolean; children?: React.ReactNode }) {
  return <div className="ios-device" data-tablet={tablet} data-page={page}>
    {page === 'session' ? children : page === 'signin' ? <SignIn /> : <AppShell defaultCurrent="Pull requests" showHeading={false}>
      {children ?? <Workspace page={page} tablet={tablet} />}
    </AppShell>}
  </div>
}

import { RecordText } from '../../../_lib/record-text'
import React, { useRef, useState } from 'react'
import { ChevronLeftIcon, MagnifyingGlassIcon, ReloadIcon, LayoutIcon, ReaderIcon, ClockIcon, MinusIcon, QuestionMarkIcon, Share2Icon } from '@radix-ui/react-icons'
import { AppShell } from '../../web/app-shell'
import { RunCard } from '../../web/views/run/card'
import { SiblingTabs } from '../../../components/sibling-tabs'
import { Button } from '../../../components/button'
import { AlarmBadge } from '../../../components/alarm-badge'
import { Decide } from '../../../components/decide'
import { Disclosure } from '../../../components/disclosure'
import { Time } from '../../../_lib/time'
import { runs, expiry, firstAttempt, incident, deviceCode } from '../../../_lib/fixtures/sb-c15-macos'
import '../../../_lib/disabled.css'
import './window.css'

const sources = {
  Monitor: ['Factory', 'Active alarms'],
  Decide: ['Retry requests'],
  Investigate: ['Run history'],
  System: ['Loops', 'Hosts', 'Sessions'],
}
const commands = [
  ['File', 'New Window', '⌘N'], ['File', 'Close', '⌘W'],
  ['Edit', 'Find', '⌘F'], ['View', 'Refresh', '⌘R'],
  ['View', 'Focus Decision', ''], ['Window', 'Next Window', '⌘`'],
  ['Help', 'Search Menus', '⇧⌘/'],
]

function Controls() {
  return <section className="mac-panel">
    <h2>Release checks</h2>
    {([
      ['Routine', MinusIcon, 'Build available'],
      ['Watch', ClockIcon, 'Feed latency above 5 s'],
      ['Decision', Share2Icon, 'Retry requested'],
      ['Unknown', QuestionMarkIcon, <>Host · Last good <Time iso={firstAttempt} /></>],
      ['Ended', null, 'Signature verified'],
    ] as const).map(([state, Mark, note]) =>
      <div className="mac-line" key={state} data-state={state}>
        <span>{Mark ? <Mark aria-hidden /> : '⚑'} {state}</span>{note}
      </div>)}
    <Disclosure reason="Publishing is on hold." summary="Show retry policy">
      Each revision allows two attempts before a reviewer must approve another.
    </Disclosure>
  </section>
}

function Shortcuts({ close, focus }: { close: () => void; focus?: () => void }) {
  const [query, search] = useState('')
  return <section className="mac-panel mac-menu" aria-label="Keyboard shortcuts">
    <div className="row"><strong>Sky Route</strong><Button onClick={close}>Close</Button></div>
    <input type="search" aria-label="Search menus" placeholder="Search menus" value={query} onChange={e => search(e.target.value)} />
    {commands.filter(row => row.join(' ').toLowerCase().includes(query.toLowerCase())).map(([menu, name, key]) =>
      <div key={name} className="mac-line">
        <small>{menu}</small>
        {key ? <>{name}<kbd>{key}</kbd></> : <Button disabled={!focus} onClick={focus}>{name}</Button>}
      </div>)}
    <small>Tab moves between groups. Use ← and → to focus an action and Space to activate it. Esc closes this overlay.</small>
  </section>
}

export function MacWindow({ page = 'shell', size = 'regular', children, defaultAccount }: {
  children?: React.ReactNode
  defaultAccount?: React.ComponentProps<typeof AppShell>['defaultAccount']
  page?: 'shell' | 'keyboard' | 'controls' | 'updates' | 'layout'
  size?: 'compact' | 'regular' | 'wide'
}) {
  const [sidebar, showSidebar] = useState(page === 'shell')
  const [inspector, inspect] = useState(true)
  const [menu, showMenu] = useState(page === 'keyboard')
  const [source, navigate] = useState('Factory')
  const [selected, select] = useState(0)
  const [search, find] = useState(false)
  const [query, filter] = useState('')
  const [refreshed, refresh] = useState(false)
  const [ack, acknowledge] = useState(false)
  const scroll = useRef<HTMLDivElement>(null)
  const proof = useRef<HTMLDivElement>(null)
  const run = runs[selected]
  const alarm = page === 'updates'
  const counts = { 'Active alarms': Number(alarm), Shelved: 0, 'Suppressed by design': 0, 'Out of service': 0, Disabled: 0 }
  const history = <aside className="mac-panel">
    <div className="eyebrow">Inspector / <RecordText>{run.id}</RecordText></div>
    <h2>History</h2>
    <Time date iso={run.updated} /><p>{run.history}</p>
    {!selected && <><Time date iso={firstAttempt} /><p>First attempt timed out</p></>}
    <hr />
    <div className="eyebrow">Linked work</div>
    <code>{run.relationship} / {run.revision}</code>
    <p>Release for macOS</p>
  </aside>
  return <div className="mac" data-size={size} data-page={page} onKeyDown={e => {
    if (children) return
    if (e.key === 'Escape') showMenu(false)
    if (e.metaKey && e.key === 'f') { e.preventDefault(); find(true) }
    if (e.metaKey && e.key === 'r') { e.preventDefault(); refresh(true) }
  }}>
    <AppShell defaultAccount={defaultAccount} showHeading={false} defaultCurrent="Pull requests">
      {children ?? <>
      <div className="row mac-bar">
        <Button aria-label="Toggle sidebar" aria-pressed={sidebar} onClick={() => showSidebar(!sidebar)}><LayoutIcon /></Button>
        <Button aria-label="Back" disabled={source === 'Factory' && !selected} onClick={() => { navigate('Factory'); select(0) }}><ChevronLeftIcon /></Button>
        <strong>{source} / <RecordText>{run.id}</RecordText></strong>
        <Button aria-label="Find" onClick={() => find(!search)}><MagnifyingGlassIcon /></Button>
        <Button aria-label="Refresh" onClick={() => refresh(true)}><ReloadIcon /></Button>
        <Button aria-label="Inspector" aria-pressed={inspector} onClick={() => inspect(!inspector)}><ReaderIcon /></Button>
        <Button onClick={() => { showMenu(!menu); scroll.current?.scrollTo(0, 0) }}>Shortcuts</Button>
      </div>
      <div className="strip">
        <button onClick={() => navigate('Factory')}>Factory</button>
        {Object.entries(counts).map(([label, n]) => <button key={label} className="count-item" onClick={() => navigate(label)}>
          {label}<b className="count" data-zero={!n}>{n}</b>
        </button>)}
      </div>
      <div className="mac-scroll" ref={scroll}>
        {search && <input autoFocus type="search" placeholder="Find runs" aria-label="Find runs" value={query} onChange={e => filter(e.target.value)} />}
        {refreshed && <p role="status">Up to date · Selection retained</p>}
        {menu && <Shortcuts close={() => showMenu(false)} focus={selected ? undefined : () => {
          showMenu(false)
          proof.current?.querySelector('button')?.focus()
        }} />}
        <div className="mac-panes">
          {sidebar && <aside className="mac-source" aria-label="Source list">
            {Object.entries(sources).map(([group, items]) => <section key={group}>
              <div className="eyebrow">{group}</div>
              {items.map(item => <button key={item} aria-current={source === item ? 'page' : undefined}
                onClick={() => navigate(item)}>{item}</button>)}
            </section>)}
          </aside>}
          <div className="mac-body">
            {alarm && <section className="mac-panel">
              <div role="alert"><AlarmBadge priority={1} count={ack ? 'Acknowledged' : 'Unacknowledged'} cause={incident} /></div>
              <div className="row"><Time iso={runs[0].updated} /> Check the publisher before retrying.
                <Button disabled={ack} onClick={() => acknowledge(true)}>Acknowledge</Button>
              </div>
            </section>}
            {source !== 'Factory' && <p>{source} · {({
              'Retry requests': 'SG-179 requires review.', 'Run history': run.history,
              Hosts: 'mac-builder-02 · Connected', Sessions: 'Ada Chen · Release review',
              Loops: 'Publish signed updates', 'Active alarms': alarm ? incident : 'No active alarms.',
            } as Record<string, string>)[source] ?? 'No matching rules.'}</p>}
            <div className="mac-split">
              <div className="mac-list">
                {page === 'controls' && <Controls />}
                <div className="eyebrow">Release / Runs</div>
                {runs.map((item, i) => (item.id + item.title).toLowerCase().includes(query.toLowerCase()) &&
                  <RunCard key={item.id} record={item} href="#mac-proof" selected={i === selected}
                    onOpen={() => select(i)} />)}
              </div>
              <div className="mac-detail" id="mac-proof" tabIndex={-1}>
                <section className="mac-panel">
                  <div className="eyebrow"><RecordText>{run.id}</RecordText> / <RecordText>{run.revision}</RecordText></div>
                  <h1>{run.title}</h1>
                  {!selected && <p>One retry · Expires <Time iso={expiry} /></p>}
                  <div className="mac-line"><small>Expected</small><RecordText>{selected ? 'Trusted key' : 'Response within 5 s'}</RecordText></div>
                  <div className="mac-line"><small>Observed</small><RecordText>{run.evidence}</RecordText></div>
                  {!selected && <p>Signature verified · Build slot available</p>}
                  {!selected && page === 'shell' && <SiblingTabs label="Publish attempts" items={{
                    'Attempt 2': <><Time iso={run.updated} /> · Retry timed out</>,
                    'Attempt 1': <><Time iso={firstAttempt} /> · Initial request timed out</>,
                  }} />}
                </section>
                {!selected && <div ref={proof} className="designed" onKeyDown={e => {
                  if (!['ArrowLeft', 'ArrowRight'].includes(e.key)) return
                  const buttons = Array.from(e.currentTarget.querySelectorAll('button:not([aria-disabled=true])'))
                  const index = buttons.indexOf(e.target as HTMLButtonElement)
                  if (index >= 0) buttons[(index + (e.key === 'ArrowRight' ? 1 : -1) + buttons.length) % buttons.length].focus()
                }}><Decide /></div>}
                {inspector && size !== 'wide' && history}
              </div>
              {inspector && size === 'wide' && history}
            </div>
          </div>
        </div>
      </div>
      </>}
    </AppShell>
  </div>
}

export function SignIn({ wake = false }) {
  const [approval, request] = useState(!wake)
  return <div className="mac-auth">
    <section className="mac-panel">
      <div className="eyebrow">Sky Route / macOS</div>
      <h1>{approval ? 'Approve this Mac' : wake ? 'Check access after wake' : 'Sign in to this Mac'}</h1>
      {approval ? <>
        <p>Enter this code at github.com/login/device. Check the device name before approving access.</p>
        <code>{deviceCode}</code>
        <p>Waiting for GitHub approval…</p>
        <label><input type="checkbox" /> Use Touch ID for future unlocks</label>
        <Button onClick={() => request(false)}>Cancel</Button>
      </> : <>
        {wake ? <p>Work is hidden and decisions are paused. After sign-in, the app checks access, reloads evidence and checks pending receipts.</p>
          : <p>Request a new code to continue with GitHub.</p>}
        <Button primary onClick={() => request(true)}>Sign in with GitHub</Button>
      </>}
    </section>
  </div>
}

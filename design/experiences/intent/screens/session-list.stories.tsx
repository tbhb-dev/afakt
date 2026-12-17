import { RecordText } from '../../../_lib/record-text'
import React, { useState } from 'react'
import { sessions } from '../../../_lib/fixtures/sb-c57-session-list'
import { Time, TimeZoneProvider, useTimeZone } from '../../../_lib/time'
import { Button } from '../../../components/button'
import { SidePanel } from '../../../components/side-panel'
import { StatusChip } from '../../../components/status-chip'
import { Composer, Message } from '../../../patterns/conversation'
import { Count } from '../../../patterns/interaction-patterns'
import { AppShell } from '../../../platforms/web/app-shell'
import { SessionWindow } from '../../../platforms/macos/stories/session-window'
import { Preview } from '../../../platforms/ios/stories/preview'
import { LinkedSheet, NativeComposer } from './native-controls'
import '../../../_lib/disabled.css'
import './native-session.css'
import './session-list.css'

export default {
  title: 'Experiences/Intent/Screens/Session list',
  parameters: { layout: 'fullscreen' },
}

type Device = 'web' | 'mac' | 'phone'
type Example = 'Populated' | 'Empty' | 'Filtered' | 'Selected'
const marks = { 'Waiting on you': 'Decision', Alarm: 'Alarm', Running: 'Routine', Done: 'Ended' } as const

function List({ device, example }: { device: Device; example: Example }) {
  const { zone, setZone } = useTimeZone()
  const [waiting, filter] = useState(example === 'Filtered')
  const [selected, select] = useState(example === 'Selected' ? 0 : -1)
  const [sheet, show] = useState(false)
  const [messages, update] = useState<Record<number, string[]>>({})
  const [media] = useState(() => matchMedia('(max-width: 64rem)'))
  const [compact, resize] = useState(media.matches)
  React.useEffect(() => {
    const change = () => resize(media.matches)
    media.addEventListener('change', change)
    return () => media.removeEventListener('change', change)
  }, [media])
  const narrow = device === 'phone' || compact
  const sidebar = device === 'mac' && !narrow
  const active = sessions[selected]
  const open = selected !== -1
  const title = active?.title ?? (open ? 'New session' : 'Sessions')
  const items = example === 'Empty' ? [] : sessions
  const list = <section className="stack session-index" aria-label="Sessions">
    {sidebar && <h2>Sessions</h2>}
    {!items.length ? <>
      <p>No sessions yet. Start with a question or describe a change.</p>
      <Button primary onClick={() => select(-2)}>Start a session</Button>
    </> : <>
      <div className="row">
        <Button aria-pressed={!waiting} onClick={() => filter(false)}>All</Button>
        <Button aria-pressed={waiting} onClick={() => filter(true)}>Waiting on you</Button>
      </div>
      {items.map((item, i) => waiting && item.state !== 'Waiting on you' ? null :
        <button key={item.title} className="session-entry" aria-current={selected === i ? 'page' : undefined}
          onClick={() => select(i)}>
          <span className="row"><strong>{item.title}</strong>
            <Time iso={new Date(Date.UTC(2026, 11, 14, 15, item.minute)).toISOString()} /></span>
          <span className="row">
            {item.state === 'Idle' ? <span>Idle</span> : <StatusChip state={marks[item.state]}>{item.state}</StatusChip>}
            <Count label="Linked" n={item.records.length} />
          </span>
        </button>)}
    </>}
  </section>
  const records = active?.records ?? []
  const linked = <div className="stack">
    <Count label="Linked" n={records.length} />
    {records.map(([name, detail]) => <details key={name}><summary><RecordText>{name}</RecordText></summary><p><RecordText>{detail}</RecordText></p></details>)}
    {!records.length && <p>No linked records yet.</p>}
  </div>
  const Reply = device === 'web' ? Composer : NativeComposer
  const chat = <div className={narrow ? 'stack' : 'pairing'}>
    <section key={selected} className="stack" aria-label="Chat">
      <div role="log" className="stack">
        {active && <>
          <div className="personal"><Message speaker="You">{active.request}</Message></div>
          <Message speaker="Agent">{active.reply}</Message>
          {records.length > 0 && <article className="cell"><RecordText>{records[0][0]}</RecordText></article>}
        </>}
        {messages[selected]?.map((text, i) => <Message key={i} speaker="You">{text}</Message>)}
      </div>
      <Reply label={active ? 'Reply' : 'Message'} send={text => update({ ...messages, [selected]: [...(messages[selected] ?? []), text] })} />
    </section>
    {narrow ? sheet && <LinkedSheet cancel="Close" close={() => show(false)}>{linked}</LinkedSheet>
      : <SidePanel>{linked}</SidePanel>}
  </div>
  const tools = <>
    {device !== 'web' && <button onClick={() => setZone(zone === 'UTC' ? 'local' : 'UTC')}>{zone === 'UTC' ? 'UTC' : 'Local'}</button>}
    {open && !sidebar && <Button onClick={() => select(-1)}>Sessions</Button>}
    {open && narrow && <Button onClick={() => show(true)}>Linked</Button>}
  </>
  const body = open ? chat : sidebar ? <p>{items.length ? 'Select a session to see its chat and linked records.' : 'Start a session in the sidebar.'}</p> : list
  const heading = device === 'web' ? <div className="row"><h1>{title}</h1>{tools}</div>
    : <header className="row"><h1>{title}</h1>{tools}</header>
  if (device === 'web') return <AppShell counts={items.length ? {
    'Active alarms': 1, Shelved: 0, 'Suppressed by design': 0, 'Out of service': 0, Disabled: 0,
  } : undefined} defaultCurrent="Session workspace" defaultCollapsed showHeading={false}>
    <div className="flow-demo session-browser">{heading}{body}</div>
  </AppShell>
  const screen = <div className="native-session"><div className="flow-demo session-browser">
    {device === 'mac' ? <SessionWindow title={title} tools={tools} sidebarContent={sidebar ? list : false}>
      <main>{body}</main>
    </SessionWindow> : <>{heading}<main>{body}</main></>}
  </div></div>
  return device === 'phone' ? <Preview page="session">{screen}</Preview> : screen
}

function story(device: Device, example: Example) {
  const label = { web: 'Web', mac: 'macOS', phone: 'iPhone' }[device]
  return { name: label + ' · ' + example, render: () =>
    <TimeZoneProvider><List device={device} example={example} /></TimeZoneProvider> }
}
export const WebPopulated = story('web', 'Populated')
export const WebEmpty = story('web', 'Empty')
export const WebFiltered = story('web', 'Filtered')
export const WebSelected = story('web', 'Selected')
export const MacPopulated = story('mac', 'Populated')
export const MacEmpty = story('mac', 'Empty')
export const MacFiltered = story('mac', 'Filtered')
export const MacSelected = story('mac', 'Selected')
export const PhonePopulated = story('phone', 'Populated')
export const PhoneEmpty = story('phone', 'Empty')
export const PhoneFiltered = story('phone', 'Filtered')
export const PhoneSelected = story('phone', 'Selected')

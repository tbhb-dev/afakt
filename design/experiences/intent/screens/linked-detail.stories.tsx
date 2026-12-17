import { RecordText } from '../../../_lib/record-text'
import React, { useLayoutEffect, useRef, useState } from 'react'
import '../../../_lib/disabled.css'
import './linked-detail.css'
import { records, request } from '../../../_lib/fixtures/sb-c61-linked-detail-per-kind'
import { Button } from '../../../components/button'
import { SidePanel } from '../../../components/side-panel'
import { StatusChip } from '../../../components/status-chip'
import { Composer, ContactCard, Message } from '../../../patterns/conversation'
import { Count, Sheet, Stamp } from '../../../patterns/interaction-patterns'
import { AppShell } from '../../../platforms/web/app-shell'
import { SessionFrame } from './native-controls'

export default {
  title: 'Experiences/Intent/Screens/Linked detail',
  parameters: { layout: 'fullscreen' },
}

type RecordItem = typeof records[number]
function status(item: RecordItem) {
  return <StatusChip state={item.state}>{item.status}</StatusChip>
}

function Linked({ kind, narrow, sheet }: { kind: RecordItem['kind']; narrow?: boolean; sheet?: boolean }) {
  const url = new URL(location.href)
  const full = records.find(item => item.id === url.searchParams.get('record'))
  const first = records.find(item => item.kind === kind)!
  const [selected, select] = useState<RecordItem | undefined>(full ?? first)
  const [visible, show] = useState(true)
  const [groups, expand] = useState([first.kind])
  const [messages, send] = useState<string[]>([])
  const [media] = useState(() => matchMedia('(max-width:46rem)'))
  const [phone, resize] = useState(media.matches)
  const modal = phone || sheet
  const trigger = useRef<HTMLElement>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  useLayoutEffect(() => {
    const change = () => resize(media.matches)
    media.addEventListener('change', change)
    return () => media.removeEventListener('change', change)
  }, [media])
  useLayoutEffect(() => {
    if (visible && selected) heading.current?.focus()
  }, [selected, visible, modal])

  function open(item: RecordItem) {
    if (!groups.includes(item.kind)) expand([...groups, item.kind])
    select(item)
    show(true)
  }
  function close() {
    show(false)
    requestAnimationFrame(() => trigger.current?.focus())
  }
  function back() {
    if (!selected) return close()
    select(undefined)
    requestAnimationFrame(() => document.getElementById(selected.id)?.focus())
  }
  if (selected) url.searchParams.set('record', selected.id)
  const detail = selected && <>
    <div className="row">
      <span className="signal">{selected.kind}</span>
      <code className="tbhbdev-text-data-small">{selected.id}</code>
      <span role="status">{status(selected)}</span>
    </div>
    <h2 ref={heading} tabIndex={-1}><RecordText>{selected.title}</RecordText></h2>
    <dl className="stack" style={{ margin: 0 }}>
      {Object.entries(selected.facts).map(([label, value]) => <div key={label}>
        <dt className="signal">{label}</dt>
        <dd style={{ margin: 0 }} className={value.startsWith('sha256:') || label === 'Head' ? 'tbhbdev-text-data-small' : undefined}><RecordText>{value}</RecordText></dd>
      </div>)}
    </dl>
    <div className="row">
      <Button primary onClick={() => open(records.find(item => item.kind === selected.next)!)}>{selected.action}</Button>
      {!full && <a href={url.href} target="_blank" rel="noopener">Open full view ↗</a>}
    </div>
  </>
  const panel = <>
    {!modal && <div className="row">
      <h2>Linked</h2>
      {selected && <Button onClick={back}>Back</Button>}
      <Button onClick={close}>Collapse</Button>
    </div>}
    {detail ?? records.map(item => {
      const expanded = groups.includes(item.kind)
      return <div className="stack" key={item.kind}>
        <Button aria-expanded={expanded} onClick={() => expand(expanded
          ? groups.filter(group => group !== item.kind) : [...groups, item.kind])}>
          {expanded ? '−' : '+'} <Count label={item.kind + 's'} n={1} />
        </Button>
        {expanded && <Button className="linked-record-row" id={item.id} onClick={() => open(item)}>
          <strong><RecordText>{item.title}</RecordText></strong>
          <span className="row">
            <span className="tbhbdev-text-data-small">{item.kind} <RecordText>{item.id}</RecordText></span>
            {status(item)}
          </span>
        </Button>}
      </div>
    })}
  </>
  return <AppShell defaultCurrent="Session workspace" defaultCollapsed showHeading={false}>
    <div className="flow-demo" data-phone-preview={sheet && !phone} onKeyDown={e => {
      if (!full && visible && !modal && e.key === 'Escape') back()
    }}>
      {full && selected ? <>
        <h1>Sky Route · {selected.kind}</h1>
        <article className="cell">{detail}</article>
        <h2>Session context</h2>
        <Message speaker="You">{request}</Message>
        <Message speaker="Agent"><RecordText>{selected.reply}</RecordText></Message>
      </> : <SessionFrame title="Flight recovery" tools={
        <Button ref={trigger} aria-expanded={visible} onClick={e => {
          trigger.current = e.currentTarget
          show(!visible)
        }}><Count label="Linked" n={records.length} /></Button>
      }>
        <div className={visible && !modal ? 'pairing' : 'stack'}
          style={visible && !modal && narrow ? { gridTemplateColumns: 'minmax(0, 1fr) var(--tbhbdev-width-lane)' } : undefined}>
          <section className="stack session-chat">
            <div className="stream stack" role="log" aria-label="Conversation">
              <div className="personal"><Message speaker="You">{request}</Message></div>
              <div className="stack">
                <Message speaker="Agent"><RecordText>{first.reply}</RecordText></Message>
                <ContactCard {...first} inspect={source => {
                  trigger.current = source
                  open(first)
                }}>{status(first)}<Stamp /></ContactCard>
              </div>
              {messages.map((text, i) => <Message key={i} speaker="You"><RecordText>{text}</RecordText></Message>)}
            </div>
            <Composer label="Reply" send={text => send([...messages, text])} />
          </section>
          {visible && (modal
            ? <Sheet title="Linked" cancel={selected ? 'Back' : 'Close'} close={back}>{panel}</Sheet>
            : <SidePanel>{panel}</SidePanel>)}
        </div>
      </SessionFrame>}
    </div>
  </AppShell>
}

export const Plan = () => <Linked kind="Plan" />
export const Issue = () => <Linked kind="Issue" />
export const Run = () => <Linked kind="Run" />
export const PullRequest = () => <Linked kind="Pull request" />
export const Release = () => <Linked kind="Release" />
export const Deployment = () => <Linked kind="Deployment" />
export const Incident = () => <Linked kind="Incident" />
export const NarrowPanel = () => <Linked kind="Pull request" narrow />
export const PhoneSheet = () => <Linked kind="Pull request" sheet />

import { RecordText } from '../../../_lib/record-text'
import React, { useLayoutEffect, useRef, useState } from 'react'
import { followUp, introduction, linked } from '../../../_lib/fixtures/sb-c62-session-empty-error-states'
import { request } from '../../../_lib/fixtures/sb-c61-linked-detail-per-kind'
import '../../../_lib/disabled.css'
import './linked-detail.css'
import { Button } from '../../../components/button'
import { SidePanel } from '../../../components/side-panel'
import { StatusChip } from '../../../components/status-chip'
import { Composer, ContactCard, Message, showLatest } from '../../../patterns/conversation'
import { Count, Sheet, Stamp } from '../../../patterns/interaction-patterns'
import { AppShell } from '../../../platforms/web/app-shell'
import { SessionFrame } from './native-controls'

type Example = 'empty' | 'loading' | 'record' | 'send' | 'offline'
type Item = typeof linked[number]

function fullView(item: Item) {
  const url = new URL('iframe.html', location.href)
  url.searchParams.set('id', 'experiences-intent-screens-linked-detail--' + item.kind.toLowerCase())
  url.searchParams.set('viewMode', 'story')
  url.searchParams.set('record', item.id)
  return <a href={url.href} target="_blank" rel="noopener">Open full view ↗</a>
}

export function SessionState({ example }: { example: Example }) {
  const empty = example === 'empty'
  const loading = example === 'loading'
  const offline = example === 'offline'
  const [failed, fail] = useState(example === 'record')
  const [unsent, pending] = useState(example === 'send')
  const [messages, send] = useState<string[]>([])
  const [media] = useState(() => matchMedia('(max-width:46rem)'))
  const [phone, resize] = useState(media.matches)
  const [desktop, expand] = useState(true)
  const [mobile, sheet] = useState(loading || failed)
  const visible = phone ? mobile : desktop
  const show = phone ? sheet : expand
  const [detail, select] = useState<Item>()
  const trigger = useRef<HTMLElement>(null)
  const chat = useRef<HTMLDivElement>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const run = linked.find(item => item.kind === 'Run')!

  useLayoutEffect(() => {
    const change = () => resize(media.matches)
    media.addEventListener('change', change)
    return () => media.removeEventListener('change', change)
  }, [media])
  useLayoutEffect(() => { showLatest(chat.current!) }, [messages, unsent])
  useLayoutEffect(() => { if (visible && detail) heading.current?.focus() }, [visible, detail])

  function back() {
    if (detail) {
      select(undefined)
      requestAnimationFrame(() => document.getElementById(detail.id)?.focus())
    } else {
      show(false)
      requestAnimationFrame(() => trigger.current?.focus())
    }
  }
  function status(item: Item) {
    return offline ? <StatusChip state="Unknown">Stale</StatusChip>
      : <StatusChip state={item.state}>{item.status}</StatusChip>
  }
  const panel = <>
    {!phone && <div className="row"><h2>Linked</h2><Button onClick={back}>{detail ? 'Back' : 'Collapse'}</Button></div>}
    {empty ? <p>No linked records yet. Plans, issues and runs appear here as the agent links them.</p>
      : loading ? <div className="stack" role="status">
        Loading linked records…<progress aria-label="Loading linked records" />
      </div>
      : detail ? <>
        <h2 tabIndex={-1} ref={heading}>{detail.kind} <RecordText>{detail.id}</RecordText></h2>
        <strong>{detail.title}</strong>
        <div className="row">{status(detail)}</div>
        {Object.entries(detail.facts).map(([label, value]) => <p key={label}><strong>{label}</strong> · {value}</p>)}
        {fullView(detail)}
      </> : linked.map(item => <section className="stack" key={item.id}>
        <div className="row"><Count label={item.kind + 's'} n={1} />{offline && 'Stale'}</div>
        {failed && item === run ? <div className="cell" role="alert">
          <strong>Couldn’t load run <RecordText>{item.id}</RecordText>.</strong>
          <p>The request timed out.</p>
          <div className="row"><Button primary onClick={() => fail(false)}>Retry</Button>{fullView(item)}</div>
        </div> : <Button className="linked-record-row" id={item.id} onClick={() => select(item)}>
          <strong>{item.title}</strong>
          <span className="row"><span className="tbhbdev-text-data-small">{item.id}</span>{status(item)}</span>
        </Button>}
      </section>)}
  </>
  return <AppShell defaultCurrent="Session workspace" defaultCollapsed showHeading={false}>
    <div className="flow-demo" onKeyDown={event => {
      if (visible && !phone && event.key === 'Escape') back()
    }}>
      <SessionFrame title={empty ? 'New session' : 'Flight recovery'} tools={
        <Button aria-expanded={visible} onClick={event => {
          trigger.current = event.currentTarget
          select(undefined)
          show(!visible)
        }}>{loading ? 'Linked · Loading…' : <Count label="Linked" n={empty ? 0 : linked.length} />}
          {offline && ' · Stale'}</Button>
      }>
        {offline && <div role="status" className="cell paused">
          <strong>Connection lost. Reconnecting…</strong>
          <p>Last update <Stamp m={-4} />. Draft a reply now. Send it when the connection returns.</p>
        </div>}
        <div className={visible && !phone ? 'pairing' : 'stack'}>
          <section className="stack session-chat">
            <div ref={chat} className="stream stack" role="log" aria-label="Conversation">
              {empty ? !messages.length && <p>{introduction}</p> : <>
                <div className="personal"><Message speaker="You">{request}</Message></div>
                <div className="stack">
                  <Message speaker="Agent">{run.reply}</Message>
                  <ContactCard {...run} inspect={source => {
                    trigger.current = source
                    if (!loading && !failed) select(run)
                    show(true)
                  }}>{status(run)}<Stamp m={-5} /></ContactCard>
                </div>
              </>}
              {example === 'send' && <div className="personal">
                <Message speaker="You">{followUp}</Message>
                {unsent && <div role="alert" className="row"><StatusChip state="Watch">Message not sent</StatusChip>
                  <Button onClick={() => pending(false)}>Retry</Button></div>}
              </div>}
              {messages.map((text, i) => <div className="personal" key={i}><Message speaker="You">{text}</Message></div>)}
            </div>
            <Composer label={empty ? 'Message' : 'Reply'} busy={offline} send={text => send([...messages, text])} />
          </section>
          {visible && (phone
            ? <Sheet title="Linked" cancel={detail ? 'Back' : 'Close'} close={back}>{panel}</Sheet>
            : <SidePanel>{panel}</SidePanel>)}
        </div>
      </SessionFrame>
    </div>
  </AppShell>
}

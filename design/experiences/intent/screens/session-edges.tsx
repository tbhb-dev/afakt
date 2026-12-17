import { RecordText } from '../../../_lib/record-text'
import { LinkedButton, LinkedSheet, NativeComposer, SessionFrame } from './native-controls'
import React, { useLayoutEffect, useRef, useState } from 'react'
import { cachedChange, change, run, turns } from '../../../_lib/fixtures/sb-c55-session-workspace-edge-states'
import '../../../_lib/disabled.css'
import { Button } from '../../../components/button'
import { SidePanel } from '../../../components/side-panel'
import { StatusChip } from '../../../components/status-chip'
import { Composer, ContactCard, Message, showLatest } from '../../../patterns/conversation'
import { Count, Sheet, Stamp } from '../../../patterns/interaction-patterns'
import { AppShell } from '../../../platforms/web/app-shell'

export function SessionEdge({ example, native }: { native?: 'mac' | 'phone' | 'tablet'; example: keyof typeof turns }) {
  const history = turns[example]
  const restricted = example === 'restricted'
  const [media] = useState(() => matchMedia(native === 'phone' || native === 'tablet' ? 'all' : '(max-width:46rem)'))
  const [phone, narrow] = useState(media.matches)
  const [desktop, expand] = useState(true)
  const [mobile, sheet] = useState(false)
  const visible = phone ? mobile : desktop
  const show = phone ? sheet : expand
  const [detail, select] = useState(false)
  const [open, unfold] = useState(true)
  const [stale, markStale] = useState(example === 'stopped')
  const record = example === 'failed' ? run
    : stale ? cachedChange
    : example === 'approval' || example === 'stopped' ? change : null
  const [decision, decide] = useState('Waiting')
  const [sent, send] = useState<string[]>([])
  const [behind, setBehind] = useState(false)
  const stream = useRef<HTMLDivElement>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const row = useRef<HTMLButtonElement>(null)
  const trigger = useRef<HTMLElement>(null)

  useLayoutEffect(() => {
    const resize = () => narrow(media.matches)
    media.addEventListener('change', resize)
    if (example === 'fresh') stream.current?.parentElement?.querySelector('textarea')?.focus()
    return () => media.removeEventListener('change', resize)
  }, [media, example])
  useLayoutEffect(() => {
    showLatest(stream.current!)
  }, [sent])
  useLayoutEffect(() => {
    if (detail && visible) heading.current?.focus()
  }, [detail, visible])

  function back() {
    if (detail) {
      select(false)
      requestAnimationFrame(() => row.current?.focus())
    } else {
      show(false)
      requestAnimationFrame(() => trigger.current?.focus())
    }
  }
  const status = restricted ? <StatusChip state="Unknown">Restricted</StatusChip>
    : record === run ? <StatusChip state="Watch">Failed</StatusChip>
    : <StatusChip state={decision === 'Waiting' ? 'Decision' : 'Ended'}>{decision}</StatusChip>
  const actions = record?.kind === 'Change' && decision === 'Waiting' && <>
    <Button primary disabled={stale} onClick={() => decide('Approved')}>Approve</Button>
    <Button disabled={stale} onClick={() => decide('Declined')}>Decline</Button>
  </>
  const count = (label: string) => <>
    <Count label={label} n={Number(!!record || restricted)} />
    {stale && ' · Stale'}
  </>
  const panel = <>
    {!phone && <div className="row"><h2>Linked</h2><Button onClick={back}>{detail ? 'Back' : 'Collapse'}</Button></div>}
    {example === 'stopped' && <div className="stack" role="status">
      {stale ? <><p>Feed stopped · Last update <Stamp m={14} /></p>
        <Button onClick={() => markStale(false)}>Reconcile links</Button></>
        : <p>Reconciled · Updated <Stamp m={19} /></p>}
    </div>}
    {detail && record ? <>
      <h2 tabIndex={-1} ref={heading}>{record.kind} · <RecordText>{record.id}</RecordText></h2>
      <strong>{record.title}</strong>
      <p>{record.evidence}</p>
      <div className="row">{status}{actions}</div>
    </> : record || restricted ? <>
      <Button aria-expanded={open} onClick={() => unfold(!open)}>
        {open ? '−' : '+'} {count(record ? record.kind + 's' : 'Issues')}
      </Button>
      {open && <div className="row">
        {record && <Button ref={row} onClick={() => select(true)}><RecordText>{record.id + ' ↗'}</RecordText></Button>}
        {status}
      </div>}
    </> : <p>Records appear here as the agent attaches them.</p>}
  </>
  const Toggle = native ? LinkedButton : Button
  const Reply = native ? NativeComposer : Composer
  const PanelSheet = native && native !== 'mac' ? LinkedSheet : Sheet
  const workspace = (
    <div className="flow-demo" onKeyDown={e => {
      if (!phone && visible && e.key === 'Escape') back()
    }}>
      <SessionFrame device={native} title={example === 'fresh' ? 'New session' : 'Board recovery'} tools={
        <Toggle aria-expanded={visible} onClick={e => {
          trigger.current = e.currentTarget
          select(false)
          show(!visible)
        }}>{count('Linked')}</Toggle>
      }>
      <div className={visible && !phone ? 'pairing' : 'stack'}>
        <section className="stack session-chat">
          <div className="stream stack" style={native ? undefined : { blockSize: '40dvh' }}
            role="log" aria-label="Conversation" ref={stream}
            onScroll={({ currentTarget: el }) => setBehind(el.scrollHeight - el.clientHeight - el.scrollTop > 1)}>
            {history.map((text, i) => i % 2 === 0
              ? <div key={i} className="personal"><Message speaker="You">{text}</Message></div>
              : <div key={i} className="stack">
                <Message speaker="Agent">{text}</Message>
                {restricted && <article className="cell"><strong>Issue</strong><div>{status}</div></article>}
                {record && <ContactCard {...record} inspect={source => {
                  trigger.current = source
                  unfold(true)
                  select(true)
                  show(true)
                }}>{status}{actions}</ContactCard>}
              </div>)}
            {sent.map((text, i) => <div key={i} className="personal"><Message speaker="You">{text}</Message></div>)}
          </div>
          {behind && <Button onClick={() => showLatest(stream.current!)}>Jump to latest</Button>}
          <Reply label={history.length ? 'Reply' : 'Message'} send={text => send([...sent, text])} />
        </section>
        {visible && (phone
          ? <PanelSheet title="Linked" cancel={detail ? 'Back' : 'Close'} close={back}>{panel}</PanelSheet>
          : <SidePanel>{panel}</SidePanel>)}
      </div>
      </SessionFrame>
    </div>
  )
  return native ? workspace : <AppShell defaultCurrent="Session workspace" defaultCollapsed showHeading={false}>{workspace}</AppShell>
}

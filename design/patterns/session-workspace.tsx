import { RecordText } from '../_lib/record-text'
import { useCockpit } from '../_lib/theme'
import { InstrumentStack } from './instrument-stack'
import { Composer, ContactCard, Message, showLatest } from './conversation'
import { replay } from '../_lib/fixtures/sb-c54-session-left-side-is-a-chat'
import React, { useState } from 'react'
import { Count, Work, Sheet } from './interaction-patterns'
import { Button } from '../components/button'
import { StatusChip } from '../components/status-chip'
import { AppShell } from '../platforms/web/app-shell'
import { Time } from '../_lib/time'
import { records } from '../_lib/fixtures/sb-c10-patterns'
import '../_lib/disabled.css'

export function LinkedRecordsPattern({
  example = '',
  initialRecord = -1,
  initialDraft = '',
  scope = '',
  notice = null as React.ReactNode,
  locked = false,
  busy = false,
  outdated = false,
}) {
  const cockpit = useCockpit()
  const key = (scope ? 'intent.' : '') + 'sky-route.mina.polar-replay' + example
  const [saved] = useState(() =>
    example ? {} : JSON.parse(sessionStorage.getItem(key) || '{}'),
  )
  const [phone, narrow] = useState(
      () => matchMedia('(max-width:46rem)').matches,
    ),
    [desktop, expand] = useState<boolean>(saved.desktop ?? !example.startsWith('Collapsed')),
    [mobile, sheet] = useState(initialRecord >= 0 || example === 'Groups' || example === 'Stack'),
    [groups, set] = useState<string[]>(saved.groups ?? (example === 'Groups' ? [] : [records[initialRecord]?.kind ?? 'Issue'])),
    [id, choose] = useState<number>(saved.id ?? initialRecord),
    [draft, type] = useState<string>(saved.draft ?? initialDraft),
    [alarm, push] = useState(busy),
    [paused, pause] = useState(example === 'FeedStopped'),
    [access, allow] = useState<boolean>(saved.access ?? (example !== 'AccessLost')),
    [linked, link] = useState<boolean>(saved.linked ?? (example !== 'Unlinked')),
    [done, finish] = useState<boolean>(saved.done ?? (example === 'NewRevision')),
    [page, full] = useState(example === 'FullPage'),
    [message, say] = useState('')
  const [sent, send] = useState<(string | null)[]>(busy ? [null] : [])
  const chat = React.useRef<HTMLDivElement>(null),
    trigger = React.useRef<HTMLElement | null>(null),
    heading = React.useRef<HTMLHeadingElement>(null),
    previous = React.useRef(-1)
  const stale = paused || outdated
  const visible = phone ? mobile : desktop
  React.useEffect(() => {
    const media = matchMedia('(max-width:46rem)')
    const change = () => narrow(media.matches)
    media.addEventListener('change', change)
    return () => media.removeEventListener('change', change)
  }, [])
  React.useEffect(() => {
    if (example) return
    sessionStorage.setItem(
      key,
      JSON.stringify({ desktop, groups, id, draft, access, linked, done }),
    )
  }, [desktop, groups, id, draft, access, linked, done])
  React.useLayoutEffect(() => {
    const stream = chat.current
    if (!stream) return
    const position = !example && !sent.length && !alarm ? sessionStorage.getItem(key + '.scroll') : null
    if (position === null) showLatest(stream)
    else stream.scrollTop = Number(position)
  }, [sent, alarm, access])
  React.useLayoutEffect(() => {
    if (!visible) return
    if (id >= 0) heading.current?.focus()
    else if (previous.current >= 0)
      document.getElementById('linked-' + previous.current)?.focus()
    previous.current = id
  }, [id, visible, page])
  const items = records.slice(0, linked ? 9 : 8).map((r, i) =>
    i === 0 && done
      ? {
          ...r,
          state: 'Closed',
          revision: 5,
          mark: 'Ended' as const,
          history: 'Mina closed the issue after replay',
        }
      : r,
  )
  function show(value: boolean) {
    if (phone) sheet(value)
    else expand(value)
  }
  function inspect(i: number, el?: HTMLElement) {
    if (el) trigger.current = el
    else if (!trigger.current)
      trigger.current = document.getElementById('session-links')
    const kind = items[i].kind
    if (!groups.includes(kind)) set([...groups, kind])
    choose(i)
    show(true)
  }
  function reply(index: number, text: string) {
    const record = items[index]
    return <div className="stack">
      <Message speaker="Agent">{text}</Message>
      <ContactCard kind={record.kind} id={record.id} title={record.title} inspect={source => inspect(index, source)}>
        <StatusChip state={record.mark}>{record.state}</StatusChip>
        {index === 5 && <StatusChip state="Alarm"><RecordText>P1 High</RecordText></StatusChip>}
      </ContactCard>
    </div>
  }
  function back() {
    if (page) full(false)
    else if (id >= 0) choose(-1)
    else {
      show(false)
      requestAnimationFrame(() =>
        (trigger.current ?? document.getElementById('session-links'))?.focus(),
      )
    }
  }
  const list = React.useRef<HTMLElement>(null)
  React.useLayoutEffect(() => {
    if (!example && visible && id < 0 && list.current && previous.current < 0) {
      list.current.scrollTop = Number(sessionStorage.getItem(key + '.panel'))
    }
  }, [visible])
  const selected = items[id]
  const panel = (
    <section
      className="cell"
      ref={list}
      style={
        phone || page || (cockpit && example === 'Stack') ? undefined : { maxHeight: '60dvh', overflowY: 'auto' }
      }
      onScroll={(e) => {
        if (!example && id < 0)
          sessionStorage.setItem(
            key + '.panel',
            String(e.currentTarget.scrollTop),
          )
      }}
    >
      <div className="row">
        {!phone && (
          <Button onClick={back}>
            {page ? 'Return to session' : selected ? 'Back' : 'Collapse'}
          </Button>
        )}
        <strong>
          {stale ? 'Stale · Reconnect before deciding' : 'Linked records'}
        </strong>
      </div>
      {selected ? (
        <>
          <h2 tabIndex={-1} ref={heading}>
            {selected.kind} · <RecordText>{selected.id}</RecordText>
          </h2>
          <Work record={selected} />
          {id === 5 && alarm && (
            <StatusChip state="Alarm"><RecordText>P1 High · Switch receiver</RecordText></StatusChip>
          )}
          <p>
            {selected.history} · Revision <RecordText>{selected.revision}</RecordText> ·{' '}
            <Time iso={selected.updated} />
          </p>
          {id === 0 && (
            <Button
              disabled={locked || stale || done}
              onClick={() => finish(true)}
            >
              Close issue
            </Button>
          )}
          <Button onClick={() => inspect(id === 7 ? 0 : 7)}>
            {id === 7 ? 'Linked issue' : 'Linked plan'}
          </Button>
          {!page && <Button onClick={() => full(true)}>Open full page</Button>}
        </>
      ) : (
        cockpit ? <InstrumentStack items={items} alarm={alarm} stale={stale} inspect={inspect} /> :
        Array.from(new Set(items.map((r) => r.kind))).map((kind) => {
          const rows = items.filter((r) => r.kind === kind),
            opened = groups.includes(kind)
          return (
            <div className="stack" key={kind}>
              <Button
                aria-expanded={opened}
                onClick={() => {
                  set(
                    opened
                      ? groups.filter((k) => k !== kind)
                      : [...groups, kind],
                  )
                  say(kind + ' · ' + rows.length)
                }}
              >
                <Count label={kind} n={rows.length} />
                <RecordText>{alarm && kind === 'Incident' && ' · P1 High'}</RecordText>
              </Button>
              {opened &&
                rows.map((r) => {
                  const i = items.indexOf(r)
                  return (
                    <Button
                      key={r.id}
                      id={'linked-' + i}
                      onClick={() => inspect(i)}
                    >
                      {r.id} · {r.title} · {r.state}
                    </Button>
                  )
                })}
            </div>
          )
        })
      )}
      <span role="status">{message}</span>
    </section>
  )
  return (
    <AppShell
      defaultCurrent={scope || undefined}
      defaultCollapsed
      showHeading={false}
      counts={{ 'Active alarms': Number(alarm) }}
    >
      <div
        className={scope ? 'flow-demo intent-screen' : 'flow-demo'}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && visible && !phone) {
            e.preventDefault()
            back()
          }
        }}
      >
        <span className="signal">
          Intent / {scope && scope + ' / '}Mina Patel
        </span>
        <h1>Polar replay</h1>
        {notice}
        <div className="row">
          <Button
            disabled={!access}
            id="session-links"
            aria-expanded={visible}
            onClick={(e) => {
              trigger.current = e.currentTarget
              show(!visible)
            }}
          >
            Linked <RecordText>{alarm && '· P1 High'}</RecordText> {stale && '· Stale'}
          </Button>
          {!locked && (
            <>
              <Button onClick={() => pause(!stale)}>
                {stale ? 'Reconcile links' : 'Pause feed'}
              </Button>
              <Button
                disabled={stale || !access}
                onClick={() => {
                  if (id === 8) choose(-1)
                  link(!linked)
                }}
              >
                {linked ? 'Unlink' : 'Link'} trace issue
              </Button>
              <Button disabled={!access || stale || alarm} onClick={() => { push(true); send([...sent, null]) }}>
                Receive alarm
              </Button>
              <Button
                onClick={() => {
                  allow(!access)
                  choose(-1)
                  show(false)
                  full(false)
                  push(false)
                  send([])
                  type('')
                }}
              >
                {access ? 'Revoke access' : 'Restore access'}
              </Button>
            </>
          )}
        </div>
        {!access ? (
          'Session unavailable'
        ) : (
          <div className={!phone && visible && !page ? 'pairing' : 'stack'}>
            <div style={{ display: page ? 'none' : 'grid' }} className="stack session-chat">
              <div
                className="stream stack"
                role="log" aria-label="Conversation" ref={chat}
                onScroll={example ? undefined : (e) =>
                  sessionStorage.setItem(
                    key + '.scroll',
                    String(e.currentTarget.scrollTop),
                  )
                }
              >
                <div className="personal"><Message speaker="You">{replay.request}</Message></div>
                {reply(0, replay.issue)}
                <div className="personal"><Message speaker="You">{replay.check}</Message></div>
                {reply(2, replay.blocked)}
                {sent.map((text, i) => text === null
                  ? <div key={i} role="alert">{reply(5, replay.alarm)}</div>
                  : <div className="personal" key={i}><Message speaker="You">{text}</Message></div>)}
              </div>
              <Composer label="Reply" value={draft} onDraft={type} readOnly={locked} send={text => send([...sent, text])} />
            </div>
            {visible &&
              (phone ? (
                <Sheet
                  title={page ? 'Full record' : 'Linked'}
                  close={back}
                  cancel={selected ? 'Back' : 'Close'}
                >
                  {panel}
                </Sheet>
              ) : (
                panel
              ))}
          </div>
        )}
      </div>
    </AppShell>
  )
}

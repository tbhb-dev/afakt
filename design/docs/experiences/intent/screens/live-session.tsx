import { RecordText } from '@afakt/ui'
import React, { useLayoutEffect, useRef, useState } from 'react'
import { SbC60LiveAgentActivityInSessionEarlier as earlier, SbC60LiveAgentActivityInSessionParallel as parallel, SbC60LiveAgentActivityInSessionQuestion as question, SbC60LiveAgentActivityInSessionRequest as request, SbC60LiveAgentActivityInSessionResult as result, SbC60LiveAgentActivityInSessionRuns as runs } from '@afakt/fixtures'
import { Button } from '@afakt/ui'
import { SidePanel } from '@afakt/ui'
import { StatusChip } from '@afakt/ui'
import { Composer, Message, showLatest } from '@afakt/ui'
import { InteractionPatternsCount as Count, Sheet, Stamp } from '@afakt/fixtures'
import { AppShell } from '@afakt/ui'
import { SessionFrame } from './native-controls'

type Example = 'running' | 'parallel' | 'waiting' | 'ended' | 'return'

export function LiveSession({ example }: { example: Example }) {
  const [media] = useState(() => matchMedia('(max-width:46rem)'))
  const [phone, narrow] = useState(media.matches)
  const [desktop, expand] = useState(true)
  const [mobile, sheet] = useState(false)
  const visible = phone ? mobile : desktop
  const show = phone ? sheet : expand
  const [open, unfold] = useState(true)
  const [selected, select] = useState<typeof runs[number]>()
  const [messages, update] = useState<{ speaker: string; text: string }[]>(
    example === 'ended' || example === 'return' ? [{ speaker: 'Agent', text: result }] : [],
  )
  const [behind, setBehind] = useState(example === 'return')
  const [unread, markUnread] = useState(example === 'return')
  const chat = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLElement>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const items = example === 'parallel' ? runs : runs.slice(0, 1)
  const waiting = example === 'waiting' && !messages.length
  const ended = messages.some(message => message.speaker === 'Agent')
  const resumed = example === 'waiting' && !waiting
  React.useEffect(() => {
    if (!resumed) return
    const timer = setTimeout(() => {
      update(history => [...history, { speaker: 'Agent', text: result }])
    }, 5000)
    return () => clearTimeout(timer)
  }, [resumed])
  const status = <StatusChip state={waiting ? 'Decision' : ended ? 'Ended' : 'Routine'}>
    {waiting ? 'Waiting on you' : ended ? 'Ended · Complete' : 'Running'}
  </StatusChip>
  const step = (run: typeof runs[number]) => waiting ? 'Choosing tab behavior'
    : ended ? 'Published the preview' : run.step

  useLayoutEffect(() => {
    const resize = () => narrow(media.matches)
    media.addEventListener('change', resize)
    return () => media.removeEventListener('change', resize)
  }, [media])
  useLayoutEffect(() => {
    if (example === 'return' && messages.length === 1) return
    if (behind && messages.at(-1)?.speaker === 'Agent') markUnread(true)
    else showLatest(chat.current!)
  }, [example, messages])
  useLayoutEffect(() => {
    if (visible && selected) heading.current?.focus()
  }, [visible, selected])

  function back() {
    if (selected) {
      select(undefined)
      requestAnimationFrame(() => document.getElementById(selected.id)?.focus())
    } else {
      show(false)
      requestAnimationFrame(() => trigger.current?.focus())
    }
  }
  const panel = <>
    {!phone && <div className="row"><h2>Linked</h2><Button onClick={back}>{selected ? 'Back' : 'Collapse'}</Button></div>}
    {selected ? <>
      <h2 ref={heading} tabIndex={-1}>Run · <RecordText>{selected.id}</RecordText></h2>
      <strong>{selected.title}</strong>
      <div className="row">{status}<span>Started <Stamp m={selected.start} /> · {selected.elapsed}</span></div>
      <p>{step(selected)}</p>
      <p>{waiting ? question : ended ? 'Pause and resume passed on desktop and phone.' : selected.evidence}</p>
    </> : <>
      <Button aria-expanded={open} onClick={() => unfold(!open)}>
        {open ? '−' : '+'} <Count label="Runs" n={items.length} />
      </Button>
      {open && items.map(run => <div className="stack" key={run.id}>
        <strong>{run.title}</strong>
        <div className="row">
          <Button id={run.id} onClick={() => select(run)}><RecordText>{run.id + ' ↗'}</RecordText></Button>
          {status}
        </div>
      </div>)}
    </>}
  </>
  return <AppShell defaultCurrent="Session workspace" defaultCollapsed showHeading={false}>
    <div className="flow-demo" onKeyDown={e => {
      if (!phone && visible && e.key === 'Escape') back()
    }}>
      <SessionFrame title="Flight replay" tools={
        <Button aria-expanded={visible} onClick={e => {
          trigger.current = e.currentTarget
          select(undefined)
          show(!visible)
        }}><Count label="Linked" n={items.length} /></Button>
      }>
        <div className={visible && !phone ? 'pairing' : 'stack'}>
          <section className="stack session-chat">
            <div ref={chat} className="stream stack" role="log" aria-label="Conversation"
              style={{ blockSize: behind ? (phone ? '34dvh' : '46dvh') : (phone ? '40dvh' : '52dvh') }}
              onScroll={({ currentTarget: el }) => {
                const away = el.scrollHeight - el.clientHeight - el.scrollTop > 1
                setBehind(away)
                if (!away) markUnread(false)
              }}>
              {example === 'return' && earlier.map((text, i) => i % 2
                ? <Message key={i} speaker="Agent">{text}</Message>
                : <div key={i} className="personal"><Message speaker="You">{text}</Message></div>)}
              <div className="personal"><Message speaker="You">{items.length > 1 ? parallel : request}</Message></div>
              {items.map(run => <div className="stack" key={run.id}>
                <Message speaker="Agent">{run.reply}</Message>
                <article className="cell" style={{ gap: 'var(--tbhbdev-space-4)', padding: 'var(--tbhbdev-space-8)' }}>
                  <div className="row"><strong>{run.title}</strong>{status}</div>
                  <div className="row">
                    <span>{step(run)}</span><span className="tbhbdev-text-data-small">{run.elapsed}</span>
                    <Button onClick={e => {
                      trigger.current = e.currentTarget
                      unfold(true)
                      select(run)
                      show(true)
                    }}><RecordText>{'Run ' + run.id + ' ↗'}</RecordText></Button>
                  </div>
                </article>
              </div>)}
              {example === 'waiting' && <Message speaker="Agent">{question}</Message>}
              {messages.map(({ speaker, text }, i) => <div key={i} className={speaker === 'You' ? 'personal' : undefined}>
                <Message speaker={speaker}>{text}</Message>
              </div>)}
            </div>
            {behind && <Button onClick={() => showLatest(chat.current!)}>{unread && 'New activity · '}Jump to latest</Button>}
            <Composer label="Reply" send={text => update(history => [...history, { speaker: 'You', text }])} />
          </section>
          {visible && (phone
            ? <Sheet title="Linked" cancel={selected ? 'Back' : 'Close'} close={back}>{panel}</Sheet>
            : <SidePanel>{panel}</SidePanel>)}
        </div>
      </SessionFrame>
    </div>
  </AppShell>
}

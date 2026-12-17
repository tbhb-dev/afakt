import { RecordText } from '../_lib/record-text'
import React from 'react'
import { useState, useEffect, useRef } from 'react'
import { Screen, Stamp, Work } from './interaction-patterns'
import { Button } from '../components/button'
import { AlarmBadge } from '../components/alarm-badge'
import { Activity } from './agent-activity'
import { Composer, Message } from './conversation'
export function Chat({
  Frame = Screen,
  locked = false,
  streaming = false,
  terminal = false,
  lost = false,
  resume = true,
}) {
  const [messages, set] = useState<string[]>([]),
    [state, update] = useState(streaming ? 'Streaming' : ''),
    [away, hold] = useState(false),
    [alarm, notify] = useState(false)
  const stream = useRef<HTMLDivElement>(null)
  const reply =
    'The winter trace repeats checkpoint 41. I can verify the reconnect patch without touching live saves.'
  const [text, write] = useState('')
  function latest() {
    const el = stream.current!
    el.scrollTop = el.scrollHeight
    hold(false)
  }
  useEffect(() => {
    if (!away && (messages.length || alarm || text)) latest()
  }, [messages, state, text, alarm])
  useEffect(() => {
    const next: Record<string, string> = {
      Sending: lost ? 'Uncertain' : 'Recorded',
      Recorded: 'Streaming',
      Reconciled: 'Streaming',
    }
    if (state === 'Streaming') {
      const timer = setTimeout(() => {
        if (text.length >= reply.length) update('Complete')
        else write(reply.slice(0, text.length + 3))
      }, 110)
      return () => clearTimeout(timer)
    }
    if (next[state]) {
      const timer = setTimeout(() => update(next[state]), 950)
      return () => clearTimeout(timer)
    }
  }, [state, text])
  return (
    <Frame
      title={terminal ? 'Recorded calls' : 'Replay audit'}
      counts={{ 'Active alarms': Number(alarm) }}
    >
      <div className="pairing">
        <div className="stack">
          <div
            className="stream stack"
            ref={stream}
            onScroll={(e) => {
              const el = e.currentTarget
              hold(el.scrollHeight - el.scrollTop - el.clientHeight > 2)
            }}
          >
            <p>
              {terminal ? 'Brief' : 'Operator'} · <Stamp m={-8} /> · Find the
              missing save.
            </p>
            {!terminal && <Message speaker="Agent">I’ll check the winter replay first.</Message>}
            <Activity locked={locked} />
            <p>
              Event · Flight runner · <Stamp /> · Trace log uploaded to
              flightlab/flight
            </p>
            {!terminal && (
              <details>
                <summary>Agent question · Which route?</summary>Operator ·
                Winter route
              </details>
            )}
            <Work />
            {messages.map((m, i) => (
              <React.Fragment key={i}>
                <p>
                  Operator · <RecordText>{`ST-${i + 1} · ${m}`}</RecordText>
                </p>
                {i < messages.length - 1 && <p>Agent · <RecordText>{reply}</RecordText></p>}
              </React.Fragment>
            ))}
            {alarm && (
              <div className="warn">
                Event · Release monitor · <Stamp />
                <AlarmBadge
                  priority={2}
                  cause="Lease renewal due"
                  count="Signing"
                />
              </div>
            )}
            {text && <p>Agent · <RecordText>{text}</RecordText></p>}
          </div>
          {!terminal && !locked && (
            <>
              <div
                role="status"
                className={
                  state === 'Complete' ? 'reply-announcement' : undefined
                }
              >
                {state === 'Complete' ? <RecordText>{`Agent · ${text}`}</RecordText> : state}
              </div>
              {away && <Button onClick={latest}>Jump to latest</Button>}
              {state === 'Uncertain' && (
                <Button onClick={() => update('No receipt')}>
                  Look up <RecordText>{`ST-${messages.length}`}</RecordText>
                </Button>
              )}
              {state === 'No receipt' && (
                <Button onClick={() => update('Reconciled')}>
                  Retry <RecordText>{`ST-${messages.length}`}</RecordText>
                </Button>
              )}
              {state === 'Streaming' && (
                <Button onClick={() => update('Interrupted')}>
                  Disconnect
                </Button>
              )}
              {state === 'Interrupted' && (
                <Button
                  onClick={() => {
                    if (!resume) {
                      write('')
                      set([])
                    }
                    update(resume ? 'Streaming' : 'Fresh start from brief')
                  }}
                >
                  {resume ? 'Reconnect and resume' : 'Start again from brief'}
                </Button>
              )}
              <p>
                <RecordText>Release plan v7 · Target 6 merges/h · Actual 4 from merge
                receipts</RecordText>
              </p>
              <Composer
                busy={
                  !['', 'Complete', 'Fresh start from brief'].includes(state)
                }
                send={(m) => {
                  set([...messages, m])
                  write('')
                  update('Sending')
                }}
              />
            </>
          )}
        </div>
        <aside className="stack">
          <h2>Session panel</h2>
          <Work panel />
          {!terminal && (
            <Button disabled={locked || alarm} onClick={() => notify(true)}>
              Receive signing alarm
            </Button>
          )}
        </aside>
      </div>
    </Frame>
  )
}

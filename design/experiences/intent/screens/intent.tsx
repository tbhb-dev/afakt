import { RecordText } from '../../../_lib/record-text'
import { RunLog } from '../../screens/run-log'
import { backgroundLines } from '../../../_lib/fixtures/sb-c41-logs-in-screens'
import React, { useState } from 'react'
import { AppShell } from '../../../platforms/web/app-shell'
import { Button } from '../../../components/button'
import { Activity } from '../../../patterns/agent-activity'
import { Question } from '../../../patterns/agent-questions'
import { Chat } from '../../../patterns/chat'
import { FactoryIndexPattern } from '../../../patterns/background-runs-and-sessions'
import { LinkedRecordsPattern } from '../../../patterns/session-workspace'
import { Screen, Stamp } from '../../../patterns/interaction-patterns'
import { empty, trace } from '../../../_lib/fixtures/sb-c21-intent-screens'
import '../../../_lib/disabled.css'
import './intent.css'

type Props = {
  page: keyof typeof empty
  state:
    | 'Typical'
    | 'Busy'
    | 'Empty'
    | 'Loading'
    | 'Error'
    | 'StaleData'
    | 'PermissionDenied'
    | 'ReadOnly'
}

export function Intent({ page, state }: Props) {
  const [recovered, recover] = useState(false)
  const busy = state === 'Busy'
  const stale = state === 'StaleData' && !recovered
  const locked = stale || state === 'ReadOnly'
  const retry = (
    <Button onClick={() => recover(true)}>{stale ? 'Refresh' : 'Retry'}</Button>
  )
  const notice = locked && (
    <div className="cell paused" role="status">
      {stale ? (
        <>
          Stale data · Last synced <Stamp m={-12} date />. Refresh before making
          changes.{retry}
        </>
      ) : (
        'Read only · You can inspect the session. Changes require editor access.'
      )}
    </div>
  )

  function Frame({
    title,
    children,
    counts,
  }: React.ComponentProps<typeof Screen>) {
    return (
      <AppShell defaultCurrent={page} showHeading={false} counts={counts}>
        <div className="flow-demo intent-screen">
          <div className="signal">◇ Sky Route / Intent / {page}</div>
          <h1>{title}</h1>
          {notice}
          {children}
        </div>
      </AppShell>
    )
  }

  if (
    !recovered &&
    ['Error', 'PermissionDenied', 'Loading', 'Empty'].includes(state)
  ) {
    return (
      <Frame title={page}>
        <section className="cell" role="status" aria-busy={state === 'Loading'}>
          {state === 'Loading' && (
            <>
              Loading session records…
              <progress aria-label="Loading" />
            </>
          )}
          {state === 'Empty' && empty[page]}
          {state === 'PermissionDenied' &&
            'Permission denied · Ask the workspace owner for session access.'}
          {state === 'Error' && (
            <>
              Session service unreachable. Your saved drafts remain on this
              device.{retry}
            </>
          )}
        </section>
      </Frame>
    )
  }
  switch (page) {
    case 'Conversation':
      return <Chat Frame={Frame} locked={locked} streaming={busy} />
    case 'Agent questions':
      return <Question Frame={Frame} locked={locked} many={busy} />
    case 'Session workspace':
      return (
        <LinkedRecordsPattern
          scope={page}
          notice={notice}
          locked={locked}
          busy={busy}
          outdated={stale}
        />
      )
    case 'Background runs and sessions':
      return (
        <FactoryIndexPattern Frame={Frame} locked={locked} all={busy}
          initialRun={busy ? 5 : state === 'Typical' ? 0 : -1}
          renderLog={(index, status, retried) => (
            <RunLog lines={backgroundLines(index, status, retried)}
              failed={status.includes('failed')}
              live={['Running', 'Waiting', 'Stopping'].includes(status)}
              error={status === 'Unknown' ? 'Telemetry unavailable · Output unknown' : undefined}
            />
          )}
        />
      )
    case 'Agent activity':
      return (
        <Frame title="Trace reconnect">
          <div className="signal">Replay audit / flightlab/flight / <RecordText>FL-82</RecordText></div>
          <Activity locked={locked} />
          {busy && (
            <div className="cell">
              Event · Flight runner · <Stamp /> · Trace archive<p><RecordText>{trace}</RecordText></p>
            </div>
          )}
        </Frame>
      )
  }
}

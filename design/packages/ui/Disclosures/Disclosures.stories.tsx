import { SbC31PatternStatesATraceOutput as traceOutput } from '@afakt/fixtures'
import React from 'react'
import { useState, useRef } from 'react'
import { Screen, Work, Count } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { StateChip } from '../StateChip/StateChip'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { SbC09PatternsRun as run } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Components/Disclosure',
  parameters: { layout: 'fullscreen' },
}

function History({
  long = false,
  initial = 'Closed',
  active = false,
  refreshed = false,
  focus = false,
}) {
  const [phase, set] = useState(initial),
    [alarm, raise] = useState(active),
    [refresh, update] = useState(refreshed)
  const summary = useRef<HTMLElement>(null)
  React.useEffect(() => {
    if (focus) summary.current?.focus()
  }, [focus])
  function read(success: boolean) {
    set('Loading')
    setTimeout(() => set(success ? 'Ready' : 'Failed'), 900)
  }
  return (
    <Screen
      counts={{ 'Active alarms': Number(alarm) }}
      title="Verify coastal replay"
    >
      <section className="cell">
        <div className="row">
          {alarm ? <AlarmBadge priority={1} count="1 runner" cause="Replay stopped" /> : <StateChip state="Watch" />}
          {alarm
            ? 'Restore the runner now'
            : 'Trace missing · Attach the signed trace'}{' '}
          by <Time iso={sample.due} />
        </div>
        <details
          open={initial !== 'Closed'}
          onToggle={(e) => {
            if (e.currentTarget.open && phase === 'Closed') read(false)
          }}
        >
          <summary ref={summary}>
            <Count label="Earlier attempts" n={3} />
          </summary>
          <div className="stack" role="status">
            {phase === 'Loading' ? (
              'Loading replay traces…'
            ) : phase === 'Failed' ? (
              <div className="row">
                Trace store timed out.
                <Button onClick={() => read(true)}>Retry</Button>
              </div>
            ) : (
              phase === 'Ready' && (
                <>
                  {[sample.timeout, sample.deploy, sample.incident].map(
                    (iso, i) => (
                      <div key={iso}>
                        <Time date iso={iso} /> ·{' '}
                        {
                          [
                            'Signature missing',
                            'Runner disconnected',
                            'No trace uploaded',
                          ][i]
                        }
                      </div>
                    ),
                  )}
                  {long && (
                    <section
                      className="stream stack"
                      tabIndex={0}
                      aria-label="Replay output"
                    >
                      {traceOutput.map((line) => (
                        <code key={line}>{line}</code>
                      ))}
                    </section>
                  )}
                  <Button
                    onClick={() => {
                      summary.current!.focus()
                      summary.current!.closest('details')!.open = false
                    }}
                  >
                    Close evidence
                  </Button>
                </>
              )
            )}
          </div>
        </details>
        <div className="row">
          <Button onClick={() => update(!refresh)}>Refresh record</Button>
          <Time iso={refresh ? sample.snapshot : sample.lastGood} />
          <Button onClick={() => raise(!alarm)}>
            {alarm ? 'Confirm recovery' : 'Receive runner alarm'}
          </Button>
        </div>
      </section>
      <h2>Agent step · Same replay</h2>
      <Work
        panel
        record={{
          ...run,
          state: alarm ? 'Replay stopped' : 'Missing trace',
          result: phase === 'Ready' ? 'Signature missing' : undefined,
        }}
      />
    </Screen>
  )
}

export const AttemptHistory = () => <History />
export const LoadingEvidence = () => <History initial="Loading" />
export const LocalRetry = () => <History initial="Failed" />
export const DatedEvidence = () => <History initial="Ready" />
export const ExpandedAfterRefresh = () => <History initial="Ready" refreshed />
export const AlarmWhileClosed = () => <History active />
export const SummaryFocus = () => <History focus />

export const LongOutput = () => <History initial="Ready" long />

import { RecordText } from '@afakt/ui'
import React from 'react'
import { useState } from 'react'
import { Screen, Stamp, Sheet, Work } from './InteractionPatterns'
import { runs } from './sb-c08-patterns'
import { issue } from './sb-c08-patterns'
import { at } from './sb-c08-patterns'
import { Button } from '@afakt/ui'
import { StatusChip } from '@afakt/ui'
import { Activity } from './AgentActivity'
export function FactoryIndexPattern({
  Frame = Screen,
  locked = false,
  all = true,
  initialRun = -1,
  renderLog = undefined as ((index: number, state: string, retried: boolean) => React.ReactNode) | undefined,
  initialSession = -1,
  delegation = 'Trace reader',
  initialOutcome = '',
}) {
  const [session, filter] = useState(all ? '' : 'Replay audit'),
    [outcome, limit] = useState(initialOutcome),
    [opened, open] = useState(initialRun)
  const [states, set] = useState(runs.map((r) => r[2])),
    [grants, change] = useState([delegation, 'Route reader'])
  const opener = React.useRef<HTMLButtonElement | null>(null)
  const attempt = useState(false)
  function run(i: number) {
    const [session, title] = runs[i]
    const state = states[i]
    return {
      ...issue,
      kind: 'Run',
      id: 'FL-' + (82 + i),
      title,
      state,
      mark: state.startsWith('✓')
        ? ('Ended' as const)
        : state === 'Unknown'
          ? ('Unknown' as const)
          : ('Routine' as const),
      values: { Session: session, Repository: 'flightlab/flight' },
      relation: session,
      history: 'Requested by Ada Chen',
      updated: at(-8 - i),
    }
  }
  const sessions = ['Replay audit', 'Route review']
  return (
    <Frame title="Sessions and runs">
      <div className="pairing">
        {sessions.map((s, i) => (
          <details open={initialSession === i} key={s} className="cell">
            <summary id={'session' + i}>
              {s} · Analyst · {grants[i]} · Expires{' '}
              <Stamp m={grants[i].includes('renewed') ? 120 : 60} /> ·{' '}
              <RecordText>{i ? '14 of 30' : '8 of 20'}</RecordText> min used ·{' '}
              {i ? 'Telemetry lost' : 'Baseline recorded'}
            </summary>
            <p>
              Operator ·{' '}
              {i
                ? 'Compare headings against winter routes.'
                : 'Trace the checkpoint mismatch.'}
            </p>
            {runs.map(
              ([name, title], index) =>
                s === name && (
                  <details key={title}>
                    <summary>
                      {title} · {states[index]}
                    </summary>
                    <Work record={run(index)} />
                    <Work record={run(index)} panel />
                    <Button
                      onClick={(e) => {
                        opener.current = e.currentTarget
                        open(index)
                      }}
                    >
                      Open {title} in session
                    </Button>
                  </details>
                ),
            )}
            <div className="row">
              {['Renew', 'Revoke'].map((a) => (
                <Button
                  key={a}
                  disabled={locked || grants[i] === 'Revoked'}
                  onClick={() =>
                    change(
                      grants.map((v, j) =>
                        i !== j
                          ? v
                          : a === 'Renew'
                            ? v.split(' ·')[0] + ' · renewed'
                            : 'Revoked',
                      ),
                    )
                  }
                >
                  {a} {s}
                </Button>
              ))}
              <Button onClick={() => filter(s)}>Show runs</Button>
            </div>
          </details>
        ))}
      </div>
      <div className="row">
        <label>
          Session{' '}
          <span className="reticle">
            <select value={session} onChange={(e) => filter(e.target.value)}>
              <option value="">All sessions</option>
              {sessions.map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </span>
        </label>
        <label>
          Outcome{' '}
          <span className="reticle">
            <select value={outcome} onChange={(e) => limit(e.target.value)}>
              <option value="">All outcomes</option>
              {[...new Set(states)].map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </span>
        </label>
      </div>
      {!runs.some(
        ([name], i) =>
          (!session || session === name) && (!outcome || outcome === states[i]),
      ) && (
        <div className="row" role="status">
          No matches in this view
          <Button
            onClick={() => {
              filter('')
              limit('')
            }}
          >
            Clear filters
          </Button>
        </div>
      )}
      {runs.map(([s, title], i) =>
        (session && s !== session) ||
        (outcome && outcome !== states[i]) ? null : (
          <section className="cell" key={title}>
            <div className="row">
              <strong>{title}</strong>
              <StatusChip
                state={
                  states[i].startsWith('✓')
                    ? 'Ended'
                    : states[i] === 'Unknown'
                      ? 'Unknown'
                      : 'Routine'
                }
              >
                {states[i].replace('✓ ', '')}
              </StatusChip>
            </div>
            <div className="row">
              flightlab/flight · <Stamp m={-8 - i} />
              <RecordText>{'· ' + (states[i] === 'Queued'
                ? 'Awaiting start'
                : states[i] === 'Unknown'
                  ? 'Last contact · Elapsed time unknown'
                  : 8 + i + ' min')}</RecordText>
              <a href={'#session' + sessions.indexOf(s)}>{s}</a>
              <Button
                ref={(node) => {
                  if (node && !opener.current && i === initialRun)
                    opener.current = node
                }}
                onClick={(e) => {
                  opener.current = e.currentTarget
                  open(i)
                }}
              >
                Open {title}
              </Button>
            </div>
          </section>
        ),
      )}
      {opened >= 0 && (
        <Sheet
          title={runs[opened][1]}
          close={() => {
            open(-1)
            requestAnimationFrame(() => opener.current?.focus())
          }}
        >
          <div role="status">
            <RecordText>{'FL-' + (82 + opened)}</RecordText> · {states[opened]}
          </div>
          <p>
            Operator · {runs[opened][1]} for {runs[opened][0]}. Requested{' '}
            <Stamp date m={-8 - opened} />
          </p>
          <Button
            disabled={
              locked ||
              !['Running', 'Waiting', 'Queued'].includes(states[opened])
            }
            onClick={() => {
              const update = (value: string) =>
                set((old) => old.map((s, i) => (i === opened ? value : s)))
              update('Stopping')
              setTimeout(() => update('✓ Ended · stopped'), 1500)
            }}
          >
            Stop {runs[opened][1]}
          </Button>
          {opened === 0 && (
            <Activity attempt={attempt} locked={locked} />
          )}
          {renderLog ? renderLog(opened, states[opened], attempt[0]) : opened !== 0 && (
            <p>
              {states[opened] === 'Unknown'
                ? 'Telemetry unavailable · Output unknown'
                : states[opened].includes('complete')
                  ? 'Verified · baseline.json written'
                  : states[opened].includes('failed')
                    ? 'Read denied · No output'
                    : 'No output recorded'}
            </p>
          )}
          <Work record={run(opened)} />
        </Sheet>
      )}
    </Frame>
  )
}

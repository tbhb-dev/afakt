import React from 'react'
import { useState } from 'react'
import { Screen, Work } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StateChip } from '../StateChip/StateChip'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { SbC09PatternsRun as run, SbC09PatternsRequests as requests } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Empty states',
  parameters: { layout: 'fullscreen' },
}

function Results({ initial = 'Filter miss', focus = false }) {
  const [mode, set] = useState(initial),
    [query, filter] = useState('Glacier'),
    [task, write] = useState('')
  return (
    <Screen title="Linked work" counts={{ 'Active alarms': 2 }}>
      <div className="row">
        <label>
          Read result{' '}
          <span className="reticle">
            <select value={mode} onChange={(e) => set(e.target.value)}>
              {[
                'First session',
                'Quiet inbox',
                'Filter miss',
                'Failed',
                'Restricted',
                'Loading',
              ].map((x) => (
                <option key={x}>{x}</option>
              ))}
            </select>
          </span>
        </label>
      </div>
      <section className="cell">
        <h2>{mode === 'Quiet inbox' ? 'Inbox' : 'Coastal route session'}</h2>
        {mode === 'Filter miss' && (
          <label>
            Filter by title
            <span className="reticle">
              <input
                autoFocus={focus}
                value={query}
                onChange={(e) => filter(e.target.value)}
              />
            </span>
          </label>
        )}
        <div className="stack" role="status">
          {!['Restricted', 'Loading'].includes(mode) && (
            <span>
              {mode === 'Failed' ? 'Last success' : 'Observed'}{' '}
              <Time iso={sample.snapshot} />
            </span>
          )}
          {mode === 'Failed' ? (
            <>
              <StateChip state="Unknown" />
              <Button onClick={() => set('Filter miss')}>Retry</Button>
            </>
          ) : mode === 'Restricted' ? (
            'Session access required. Ask the workspace owner.'
          ) : mode === 'Loading' ? (
            'Checking linked work…'
          ) : mode === 'First session' ? (
            <>
              {!task ? 'No linked work yet' : 'Draft task'}
              <label>
                State the first task
                <span className="reticle">
                  <textarea
                    value={task}
                    onChange={(e) => write(e.target.value)}
                  />
                </span>
              </label>
            </>
          ) : mode === 'Quiet inbox' ? (
            <span>
              No requests · Next check <Time iso={sample.secondDue} />
            </span>
          ) : run.title.toLowerCase().includes(query.toLowerCase()) ? (
            <Work record={run} />
          ) : (
            <>
              No matches in this view
              <Button
                onClick={() => {
                  filter('')
                  document
                    .querySelector<HTMLInputElement>('main input')
                    ?.focus()
                }}
              >
                Clear filters
              </Button>
            </>
          )}
        </div>
      </section>
    </Screen>
  )
}

export const ScopedResults = () => <Results />
export const FirstSession = () => <Results initial="First session" />
export const QuietInbox = () => <Results initial="Quiet inbox" />
export const FilterMiss = () => <Results initial="Filter miss" />
export const FailedRead = () => <Results initial="Failed" />
export const RestrictedAccess = () => <Results initial="Restricted" />
export const Loading = () => <Results initial="Loading" />
export const FilterFocus = () => <Results focus />

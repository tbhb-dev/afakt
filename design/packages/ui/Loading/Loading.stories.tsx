import { SbC32PatternStatesBDraftComment as draftComment } from '@afakt/fixtures'
import React from 'react'
import { useState } from 'react'
import { Screen, Work, Count } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { ContentSkeleton } from '../ContentSkeleton/ContentSkeleton'
import { Spinner } from '../Spinner/Spinner'
import { TimesSample as sample } from '@afakt/fixtures'
import { SbC09PatternsRun as run, SbC09PatternsJobs as jobs } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Loading',
  parameters: { layout: 'fullscreen' },
}

function ReplayRead({
  initialDraft = '',
  initialSelected = 'Coastal replay',
  initialPhase = 'First load',
  initialMore = false,
}) {
  const [phase, set] = useState(initialPhase),
    [revision, receive] = useState(7),
    [more, extend] = useState(initialMore),
    [draft, write] = useState(initialDraft),
    [selected, pick] = useState(initialSelected)
  const busy = ['First load', 'Refreshing', 'Partial'].includes(phase)
  const record = {
    ...run,
    title: selected,
    revision,
    id: 'flight-' + (284 + jobs.findIndex((j) => j[0] === selected)),
    values: { Host: jobs.find((j) => j[0] === selected)![1], Stage: 'Verify' },
    updated: revision === 7 ? sample.lastGood : sample.snapshot,
  }
  return (
    <Screen title="Replay evidence">
      <label>
        Read phase{' '}
        <span className="reticle">
          <select value={phase} onChange={(e) => set(e.target.value)}>
            {[
              'Identity',
              'First load',
              'Refreshing',
              'Partial',
              'Failed',
              'Ready',
              'Submitting',
              'Uncertain write',
              'Receipt',
            ].map((x) => (
              <option key={x}>{x}</option>
            ))}
          </select>
        </span>
      </label>
      <div role="status">
        {phase === 'Submitting'
          ? 'Waiting for the replay receipt…'
          : phase === 'Identity'
            ? 'Checking identity…'
            : phase === 'First load'
              ? 'Finding replay hosts…'
              : phase === 'Refreshing'
                ? 'Refreshing · Last observation retained'
                : phase === 'Partial'
                  ? 'Partial coverage · Waiting for south'
                  : phase === 'Failed'
                    ? 'Evidence unavailable'
                    : phase === 'Receipt'
                      ? 'Receipt found · Replay queued once'
                      : phase === 'Uncertain write'
                        ? 'Response lost · Check before retrying'
                        : 'Evidence loaded'}
      </div>
      {phase === 'Identity' && (
        <Button onClick={() => set('First load')}>Confirm identity</Button>
      )}
      {phase !== 'Identity' && (
        <>
          <section className="cell" aria-busy={busy}>
            <h2>Factory · Replay runs</h2>
            {phase === 'First load' ? (
              <ContentSkeleton />
            ) : (
              <>
                {phase === 'Partial' && (
                  <div className="row">
                    <Count label="Hosts read" n={2} />
                    <Count label="Expected" n={3} />
                  </div>
                )}
                {jobs.slice(0, more ? 4 : 2).map(([name]) => (
                  <Button
                    key={name}
                    aria-pressed={selected === name}
                    onClick={() => pick(name)}
                  >
                    {name}
                  </Button>
                ))}
                {!more && (
                  <Button onClick={() => extend(true)}>Load more</Button>
                )}
                <Work record={record} />
              </>
            )}
            <div className="row">
              {(busy || phase === 'Failed') && (
                <Button
                  onClick={() => {
                    receive(8)
                    set('Ready')
                  }}
                >
                  {phase === 'Failed' ? 'Retry' : 'Complete read'}
                </Button>
              )}
              <Button
                disabled={phase !== 'Ready'}
                onClick={() => {
                  set('Submitting')
                  setTimeout(
                    () =>
                      set((current) =>
                        current === 'Submitting' ? 'Uncertain write' : current,
                      ),
                    650,
                  )
                }}
              >
                {phase === 'Submitting' ? 'Queuing replay…' : 'Queue replay'}
              </Button>
              {phase === 'Submitting' && (
                <Button onClick={() => set('Receipt')}>Receive receipt</Button>
              )}
              {phase === 'Uncertain write' && (
                <Button onClick={() => set('Receipt')}>Find receipt</Button>
              )}
              {(phase === 'Ready' || phase === 'Refreshing') && (
                <Button onClick={() => set('Refreshing')}>Refresh</Button>
              )}
              {phase === 'Refreshing' && <Spinner label="Refreshing" />}
            </div>
          </section>
          <section className="cell">
            <h2>Session</h2>
            <label>
              Message
              <span className="reticle"><textarea value={draft} onChange={(e) => write(e.target.value)} /></span>
            </label>
            {phase !== 'First load' && <Work panel record={record} />}
          </section>
        </>
      )}
    </Screen>
  )
}

export const EvidenceRead = () => <ReplayRead />
export const IdentityCheck = () => <ReplayRead initialPhase="Identity" />
export const Refreshing = () => <ReplayRead initialPhase="Refreshing" />
export const PartialCoverage = () => <ReplayRead initialPhase="Partial" />
export const ReadFailed = () => <ReplayRead initialPhase="Failed" />
export const Ready = () => <ReplayRead initialPhase="Ready" />
export const MoreRows = () => <ReplayRead initialPhase="Ready" initialMore />
export const Submitting = () => <ReplayRead initialPhase="Submitting" />
export const UncertainWrite = () => <ReplayRead initialPhase="Uncertain write" />
export const ReceiptFound = () => <ReplayRead initialPhase="Receipt" />

export const FirstLoad = () => (
  <ReplayRead initialPhase="First load" initialDraft={draftComment} />
)
export const RetainedSelection = () => (
  <ReplayRead initialPhase="Refreshing" initialSelected={jobs[1][0]} initialDraft={draftComment} />
)

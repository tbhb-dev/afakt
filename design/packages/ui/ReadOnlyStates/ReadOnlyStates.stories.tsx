import { RecordText } from '../RecordText/RecordText'
import React, { useState } from 'react'
import { Screen, Work } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { Time } from '../Time/Time'
import {
  SbC10PatternsRecords as records,
  SbC10PatternsObserved as observed,
  SbC10PatternsAt as at,
  SbC10PatternsRevision as revision,
} from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  tags: ['draft'],
  title: 'Patterns/Read-only states',
  parameters: { layout: 'fullscreen' },
}
function EvidenceForm({
  initialMissing = false,
  initialStale = false,
  initialFocus = false,
  initialLock = 'Locked',
}) {
  const [lock, set] = useState(initialLock),
    [note, edit] = useState('Repeat with standby telemetry'),
    [msg, say] = useState('')
  return (
    <Screen title="Replay evidence">
      <div className="pairing">
        <section className="cell">
          <h2>Original statement · Closed revision</h2>
          <p>Restore the last route within two seconds of reconnecting.</p>
          <Work record={records[0]} />
        </section>
        <section className="cell">
          <h2>Observed · Receiver trace</h2>
          <p>
            Recovery · {initialMissing ? 'Unknown' : initialStale ? (
              <><RecordText>Stale · 3 s · Last good</RecordText> <Time iso={at(-23)} /></>
            ) : <><RecordText>3 s ·</RecordText> <Time iso={observed} /></>}
          </p>
          <p>
            <RecordText>Standby · Stale · 1.8 s · Last good</RecordText> <Time iso={at(-23)} />
          </p>
          <p>Backup · Unknown</p>
          <label>
            Source revision
            <span className="reticle">
              <textarea
                rows={2}
                autoFocus={initialFocus}
                readOnly
                aria-describedby="source"
                className="record-id" value={revision}
                onFocus={(e) => e.target.select()}
              />
            </span>
          </label>
          <p id="source">
            Supplied by the build service. Session notes cannot change this
            record.
          </p>
          <Button
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(revision)
                say('Copied')
              } catch {
                say('Select the revision and use the system copy command')
              }
            }}
          >
            Copy revision
          </Button>
          <span role="status">{msg}</span>
        </section>
      </div>
      <section className="cell">
        <label>
          Session note
          <span className="reticle">
            <textarea
              rows={2}
              aria-describedby="reason"
              readOnly={lock !== 'Editing'}
              value={note}
              onChange={(e) => edit(e.target.value)}
            />
          </span>
        </label>
        <p id="reason" role="status">
          {lock === 'Locked' ? 'Mina is editing. Wait for release.' : lock}
        </p>
        <Button
          onClick={() =>
            set(
              lock === 'Locked'
                ? 'Released'
                : lock === 'Editing'
                  ? 'Saved'
                  : 'Editing',
            )
          }
        >
          {lock === 'Locked'
            ? 'Simulate lock release'
            : lock === 'Editing'
              ? 'Save'
              : 'Edit'}
        </Button>
      </section>
    </Screen>
  )
}

export const RecordedResult = () => <EvidenceForm />
export const LockReleased = () => <EvidenceForm initialLock="Released" />
export const MixedForm = () => <EvidenceForm initialLock="Editing" />
export const SavedNote = () => <EvidenceForm initialLock="Saved" />
export const SourceSelection = () => <EvidenceForm initialFocus />
export const MissingEvidence = () => <EvidenceForm initialMissing />
export const StaleEvidence = () => <EvidenceForm initialStale />

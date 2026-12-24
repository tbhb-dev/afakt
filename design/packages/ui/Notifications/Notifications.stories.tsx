import { RecordText } from '../RecordText/RecordText'
import { SbC32PatternStatesBTraceNames as traceNames } from '@afakt/fixtures'
import React, { useState } from 'react'
import { Screen, Count, Work, Sheet } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StateChip } from '../StateChip/StateChip'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { Time } from '../Time/Time'
import { SbC10PatternsRecords as records, SbC10PatternsObserved as observed, SbC10PatternsAt as at } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  tags: ['draft'],
  title: 'Patterns/Notifications',
  parameters: { layout: 'fullscreen' },
}
function Notices({
  initialSaved = false,
  initialHistory = false,
  initialOut = true,
  initialError = false,
  initialHits = 0,
  initialLocked = false,
  initialAck = false,
  initialDetail = -1,
}) {
  const [out, recover] = useState(initialOut),
    [name, type] = useState(''),
    [error, warn] = useState(initialError),
    [receipts, log] = useState<string[]>(initialHistory ? traceNames : initialSaved ? [traceNames[0]] : []),
    [notice, set] = useState(initialSaved ? 'Saved ' + traceNames[0] : ''),
    [hits, push] = useState(initialHits),
    [locked, lock] = useState(initialLocked),
    [ack, read] = useState(initialAck),
    [detail, open] = useState(initialDetail)
  React.useEffect(() => {
    if (notice) {
      const timer = setTimeout(() => set(''), 4000)
      return () => clearTimeout(timer)
    }
  }, [notice])
  return (
    <Screen
      title="Navigation · Notices"
      counts={{ now: Number(!!hits), today: 0 }}
    >
      {out && (
        <section className="cell">
          <strong>Staging trace service unavailable</strong>Keep the local
          recording. Retry before uploading.
          <Button onClick={() => recover(false)}>Retry connection</Button>
        </section>
      )}
      <div role="alert">
        <RecordText>{hits > 0 &&
          !ack &&
          'Now · Route updates stopped · Switch to standby now'}</RecordText>
      </div>
      <div className="pairing">
        <form
          className="cell"
          onSubmit={(e) => {
            e.preventDefault()
            warn(!name.trim())
            if (name.trim()) {
              log([...receipts, name])
              set('Saved ' + name)
              type('')
            }
          }}
        >
          <label>
            Local trace name
            <span className="reticle">
              <input
                aria-invalid={error}
                value={name}
                onChange={(e) => type(e.target.value)}
              />
            </span>
          </label>
          {error && <span role="alert">Enter a trace name</span>}
          <div className="row">
            <Button primary>Save trace</Button>
            <span role="status"><RecordText>{notice}</RecordText></span>
            {notice && (
              <Button type="button" onClick={() => set('')}>
                Dismiss
              </Button>
            )}
          </div>
          <h2>Receipts</h2>
          {receipts.map((x, i) => (
            <p key={i}>
              <Time iso={at(i)} /> · Saved {x}
            </p>
          ))}
        </form>
        <section className="cell">
          <h2>Conversation</h2>
          <p>
            Event · Replay finished · <Time iso={observed} />
          </p>
          <p>
            <StateChip state="Watch" /> Latency rising
          </p>
          <p>
            <StateChip state="Decision" /> Repeat replay? No deadline · safe to
            wait
          </p>
          <Button onClick={() => open(2)}>Inspect run</Button>
          {hits > 0 && (
            <Button onClick={() => open(5)}>
              Event · INC-42 · {ack ? 'Acknowledged' : 'Switch to standby'}
            </Button>
          )}
        </section>
      </div>
      <div className="row">
        <Button onClick={() => push(hits + 1)}>
          {hits ? 'Repeat incident' : 'Receive alarm'}
        </Button>
        <label>
          <span className="reticle">
            <input
              type="checkbox"
              checked={locked}
              onChange={() => lock(!locked)}
            />
          </span>{' '}
          Lock phone preview
        </label>
      </div>
      {hits > 0 && (
        <section className="cell">
          <h2>Phone · {locked ? 'Locked' : 'Unlocked'}</h2>
          {locked ? (
            'Urgent update · Unlock to view'
          ) : (
            <>
              <div className="row"><AlarmBadge level="now" state={ack ? 'acknowledged' : 'open'} /> <RecordText>INC-42 · Route updates stopped</RecordText></div>
              <Count label="Reports" n={hits} />
              {ack ? (
                'Mina acknowledged the alarm · Switch still required'
              ) : (
                <Button onClick={() => read(true)}>Acknowledge</Button>
              )}
              <Button onClick={() => open(5)}>Open incident</Button>
            </>
          )}
        </section>
      )}
      {detail >= 0 && (
        <Sheet title="Factory record" close={() => open(-1)}>
          <Work record={records[detail]} />
        </Sheet>
      )}
    </Screen>
  )
}

export const DeliveryChannels = () => <Notices />
export const FieldError = () => <Notices initialError initialOut={false} />
export const SavedTrace = () => <Notices initialSaved initialOut={false} />
export const ReceiptHistory = () => <Notices initialHistory initialOut={false} />
export const EventWatchAndDecision = () => <Notices initialOut={false} />
export const NewAlarm = () => <Notices initialHits={1} />
export const RepeatedIncident = () => <Notices initialHits={5} />
export const LockedPreview = () => <Notices initialHits={1} initialLocked />
export const Acknowledged = () => <Notices initialHits={3} initialAck />
export const IncidentDetail = () => <Notices initialHits={1} initialDetail={5} />

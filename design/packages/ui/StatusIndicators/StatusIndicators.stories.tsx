import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { RecordText } from '../RecordText/RecordText'
import React, { useState } from 'react'
import { Screen, Count, Work } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StatusChip } from '../StatusChip/StatusChip'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { RangeIndicator } from '../RangeIndicator/RangeIndicator'
import { SbC10PatternsRecords as records } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  title: 'Patterns/Status indicators',
  parameters: { layout: 'fullscreen' },
}
function Receiver({
  initialOk = false,
}) {
  const [ok, restore] = useState(initialOk)
  const run = {
    ...records[2],
    state: ok ? 'Complete' : 'Blocked',
    mark: ok ? ('Ended' as const) : ('Watch' as const),
    result: ok
      ? 'Recovered in 1.7 s'
      : 'Receiver timed out after three seconds',
  }
  return (
    <Screen title="Receiver health" counts={{ 'Active alarms': ok ? 2 : 3 }}>
      <div className="pairing">
        <section className="cell">
          <h2>Session · Polar route</h2>
          <Work record={run} />
          <p>
            <StatusChip state="Watch" /> Pilot plan · Late
          </p>
          <p>
            <StatusChip state="Decision" /> Change pilot date
          </p>
          <p>
            <StatusChip state="Unknown" /> <RecordText>Backup · Last seen 18 min ago</RecordText>
          </p>
          <RangeIndicator name="Queue age" value={ok ? 4 : 23} target={20} lastGood={exampleTimes.lastGood} />
        </section>
        <section className="cell">
          <h2>Factory · Exceptions</h2>
          {!ok && (
            <AlarmBadge
              priority={1}
              count="INC-42"
              cause="Route updates stopped"
            />
          )}
          <AlarmBadge
            priority={2}
            count="INC-39"
            cause="Standby pool exhausted"
          />
          <AlarmBadge
            priority={3}
            count="INC-37"
            cause="Archive disk nearly full"
          />
          <div className="cell">
            <h2>Polar route replay</h2>
            <div role="status">
              <StatusChip state={run.mark}>{run.state}</StatusChip> <RecordText>{run.result}</RecordText>
            </div>
            <div className="row">
              <Count label="Affected" n={ok ? 0 : 1} />
              <Count label="Completed" n={ok ? 4 : 3} />
            </div>
            {!ok && (
              <p>
                <StatusChip state="Watch">Failed</StatusChip> Receiver ·{' '}
                <StatusChip state="Watch">Stuck</StatusChip> Replay
              </p>
            )}
          </div>
          <Button onClick={() => restore(!ok)}>
            {ok ? 'Simulate timeout' : 'Restore receiver'}
          </Button>
        </section>
      </div>
      <div className="row">
        <StatusChip state="Routine">Running</StatusChip> Trace capture{' '}
        <StatusChip state="Ended">Complete</StatusChip> Packet validation
      </div>
    </Screen>
  )
}

export const ServiceAndPlan = () => <Receiver />
export const Recovered = () => <Receiver initialOk />

export const RoutineActivity = () => (
  <Screen title="Route recording" counts={{ 'Active alarms': 0 }}>
    <div className="row"><StatusChip state="Routine">Running</StatusChip> Capture standby packets</div>
    <div className="row"><StatusChip state="Ended">Complete</StatusChip> Verify primary trace</div>
  </Screen>
)

export const NoExceptions = () => (
  <Screen title="Receiver exceptions" counts={{ 'Active alarms': 0 }}>
    <p>No exceptions across the northern receivers</p>
  </Screen>
)

export const MissingObservation = () => (
  <Screen title="Standby coverage">
    <div className="row"><StatusChip state="Unknown" /> <RecordText>Last reply 18 minutes ago</RecordText></div>
  </Screen>
)

export const SafeWait = () => (
  <Screen title="Pilot schedule" scope="Issues">
    <div className="row"><StatusChip state="Watch" /> Late · Waiting for a replay trace</div>
    <div className="row"><StatusChip state="Decision" /> Move the pilot date? No deadline · safe to wait</div>
  </Screen>
)

export const LongCause = () => (
  <Screen title="Northern receiver" counts={{ 'Active alarms': 1 }}>
    <AlarmBadge priority={1} count="INC-42" cause="Route updates stopped after the standby receiver rejected the last confirmed checkpoint. Switch to the southern receiver now." />
  </Screen>
)

export const AlarmPriorities = () => (
  <Screen title="Active alarms" counts={{ 'Active alarms': 3 }}>
    <AlarmBadge priority={1} count="INC-42" cause="Route updates stopped" />
    <AlarmBadge priority={2} count="INC-39" cause="Standby pool exhausted" />
    <AlarmBadge priority={3} count="INC-37" cause="Archive disk nearly full" />
  </Screen>
)

export const BlockedParent = () => (
  <Screen title="Polar route replay">
    <div className="row">
      <StatusChip state="Watch">Blocked</StatusChip>
      Receiver timed out after three seconds
    </div>
    <div className="row">
      <Count label="Completed" n={3} />
      <Count label="Affected" n={1} />
    </div>
    <section className="cell">
      <div className="row"><StatusChip state="Watch">Failed</StatusChip> Receiver handover</div>
      <div className="row"><StatusChip state="Watch">Stuck</StatusChip> Replay verification</div>
    </section>
  </Screen>
)

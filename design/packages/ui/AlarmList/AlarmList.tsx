import React from 'react'
import { AlarmBadge, type AlarmLevel, type AlarmState } from '../AlarmBadge/AlarmBadge'
import { Time, useTimeZone } from '../Time/Time'
import './AlarmList.css'

/** One alarm, as the list shows it. Each time is in ISO 8601 format with its UTC offset. */
export type Alarm = {
  /** The short number that people use for the alarm, such as `A-17`. */
  number: string
  /** What's wrong. */
  title: string
  /** How soon somebody has to act. */
  level: AlarmLevel
  /** What happens if nobody acts. */
  consequence: string
  /** Who has the alarm now. */
  responders: ('agent' | 'operator')[]
  /** When the agent's time is up. Leave it out if there's no deadline. */
  agent_until?: string
  /** What somebody has tried so far, oldest first. */
  tried: string[]
  /** When the alarm began. */
  raised_at: string
} & ({ state: 'shelved'; /** When the shelving ends. */ shelved_until: string }
  | { state: Exclude<AlarmState, 'shelved'>; shelved_until?: undefined })

// A time that nobody can read counts as the oldest, so its alarm doesn't sink to the end.
const began = (alarm: Alarm) => Date.parse(alarm.raised_at) || 0

const byUrgency = (a: Alarm, b: Alarm) =>
  Number(b.level === 'now') - Number(a.level === 'now') ||
  Number(b.responders.includes('operator')) - Number(a.responders.includes('operator')) ||
  began(a) - began(b)

function responder(responders: Alarm['responders']) {
  if (!responders.length) return 'Nobody yet'
  if (!responders.includes('agent')) return 'You'
  return responders.includes('operator') ? 'You and an agent' : 'An agent'
}

// Rounds down, so that nobody counts on time that isn't there.
function timeLeft(milliseconds: number) {
  const minutes = Math.floor(milliseconds / 60_000)
  if (minutes < 1) return 'less than 1 min left'
  const parts = [[Math.floor(minutes / 60), 'h'], [minutes % 60, 'min']] as const
  return parts.filter(([n]) => n).map(([n, unit]) => n + ' ' + unit).join(' ') + ' left'
}

function AgentTime({ until, readAt }: { until: string; readAt: string }) {
  const { zone } = useTimeZone()
  const left = Date.parse(until) - Date.parse(readAt)
  if (Number.isNaN(left)) return <> · until <Time iso={until} date /></>
  if (left <= 0) return <> · time is up</>
  const day = (iso: string) => new Date(iso).toLocaleDateString('en', { timeZone: zone === 'UTC' ? 'UTC' : undefined })
  return <> · {timeLeft(left)}, until <Time iso={until} date={day(until) !== day(readAt)} /></>
}

export function AlarmList({ alarms, readAt }: {
  /** The alarms, in any order. The list sorts them and leaves out the closed ones. */
  alarms: Alarm[]
  /** When the server gave its answer, in ISO 8601 format with its UTC offset. The time left counts from here, not from the device's clock. */
  readAt: string
}) {
  const shown = alarms.filter(alarm => alarm.state !== 'closed').sort(byUrgency)
  return (
    <div className="alarm-list">
      <p className="muted">As of <Time iso={readAt} date /></p>
      {!shown.length ? <p>Nobody has to act</p> : (
        // Without the role, Safari doesn't announce a list that has no markers.
        <ol role="list">
          {shown.map(alarm => (
            <li key={alarm.number}>
              <div className="row">
                <AlarmBadge level={alarm.level} state={alarm.state} />
                <span className="record-id">{alarm.number}</span>
              </div>
              <h3>{alarm.title}</h3>
              <p>{alarm.consequence}</p>
              <dl>
                {alarm.state === 'shelved' && (
                  <div><dt>Shelved until</dt><dd><Time iso={alarm.shelved_until} date /></dd></div>
                )}
                <div>
                  <dt>Who has it</dt>
                  <dd>
                    {responder(alarm.responders)}
                    {alarm.responders.includes('agent') && alarm.agent_until != null && <AgentTime until={alarm.agent_until} readAt={readAt} />}
                  </dd>
                </div>
                <div>
                  <dt>Tried</dt>
                  <dd>
                    {!alarm.tried.length ? 'Nothing yet' : (
                      <ol>{alarm.tried.map((entry, index) => <li key={index}>{entry}</li>)}</ol>
                    )}
                  </dd>
                </div>
              </dl>
            </li>
          ))}
        </ol>
      )}
    </div>
  )
}

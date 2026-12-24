import React from 'react'
import { AlarmPriority } from '../AlarmBadge/AlarmBadge'
import { Time } from '../Time/Time'

const groups = ['Shelved', 'Suppressed by design', 'Out of service'] as const
export type Withheld = {
  tag: string
  priority: 1 | 2 | 3
  actor: string
  reason: string
  since: string
} & ({ handling: 'Shelved'; until: string } | { handling: 'Suppressed by design' | 'Out of service' })

export function WithheldAlarms({ alarms, onExpire }: {
  /** The withheld alarms, with times in ISO 8601 format. A shelved alarm leaves the list at its `until` time. */
  alarms: Withheld[]
  /** Runs once with an alarm's `tag` when its shelving ends. */
  onExpire: (tag: string) => void
}) {
  const [sort, setSort] = React.useState('Time')
  const [now, setNow] = React.useState(Date.now)
  const expired = React.useRef(new Set<string>())
  React.useEffect(() => {
    const refresh = () => {
      const time = Date.now()
      setNow(time)
      for (const alarm of alarms) {
        if (alarm.handling !== 'Shelved' || Date.parse(alarm.until) > time) continue
        const key = alarm.tag + '/' + alarm.until
        if (!expired.current.has(key)) {
          expired.current.add(key)
          onExpire(alarm.tag)
        }
      }
    }
    refresh()
    const timer = setInterval(refresh, 1000)
    return () => clearInterval(timer)
  }, [alarms, onExpire])

  const time = (alarm: Withheld) => Date.parse(alarm.handling === 'Shelved' ? alarm.until : alarm.since)
  return (
    <div>
      <label>Sort by{' '}
        <select value={sort} onChange={event => setSort(event.target.value)}>
          <option>Time</option>
          <option>Priority</option>
        </select>
      </label>
      {groups.map(group => {
        const rows = alarms.filter(alarm => alarm.handling === group &&
          (alarm.handling !== 'Shelved' || time(alarm) > now))
          .sort((a, b) => (sort === 'Priority' && a.priority - b.priority) || time(a) - time(b))
        return (
          <section key={group}>
            <h3>{group} ({rows.length})</h3>
            <ol>
              {rows.map(row => {
                const seconds = Math.ceil((time(row) - now) / 1000)
                return (
                  <li key={row.tag}>
                    <strong>{row.tag}</strong> · <AlarmPriority priority={row.priority} /> · {row.actor} · {row.reason}
                    <div>Since <Time iso={row.since} date /></div>
                    {row.handling === 'Shelved' && (
                      <div>{Math.floor(seconds / 60)} min {seconds % 60} s left · Until <Time iso={row.until} date /></div>
                    )}
                  </li>
                )
              })}
            </ol>
          </section>
        )
      })}
    </div>
  )
}

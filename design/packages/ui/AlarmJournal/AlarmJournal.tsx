import React from 'react'
import { Timeline } from '../Timeline/Timeline'

export function AlarmJournal({ events }: {
  /** The alarm events, in any order. The journal shows the newest first. `time` is in ISO 8601 format. */
  events: {
    id: string
    time: string
    actor: string
    tag: string
    priority: 1 | 2 | 3
    transition: string
    reason: string
  }[]
}) {
  return events.length ? (
    <Timeline events={[...events].sort((a, b) => Date.parse(b.time) - Date.parse(a.time)).map(event => ({
      id: event.id,
      time: event.time,
      actor: event.actor,
      action: event.tag + ' · P' + event.priority + ' · ' + event.transition,
      change: event.reason,
    }))} />
  ) : <p>No alarm events</p>
}

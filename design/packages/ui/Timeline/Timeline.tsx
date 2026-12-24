import React from 'react'
import { Time } from '../Time/Time'

export function Timeline({ events }: {
  /** The events, in the order to show them. `time` is in ISO 8601 format, and each `id` is a link target on the page. */
  events: { id: string; actor: string; action: string; time: string; change: string }[]
}) {
  return (
    <ol>
      {events.map(event => (
        <li key={event.id} id={event.id}>
          <a href={'#' + event.id}>{event.actor} · {event.action} · <Time iso={event.time} date /></a>
          <div>{event.change}</div>
        </li>
      ))}
    </ol>
  )
}

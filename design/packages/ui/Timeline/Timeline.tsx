import React from 'react'
import { Time } from '../Time/Time'

export function Timeline({ events }: {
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

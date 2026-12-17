import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function AlarmCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-alarm-card"
      layout="card"
      label="cause"
      fields={["priority", "responder"]}
    />
  )
}

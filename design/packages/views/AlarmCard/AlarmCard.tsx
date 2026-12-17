import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AlarmCard.css'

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

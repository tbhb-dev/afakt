import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function SessionCard(props: ViewProps) {
  return <Card {...props}
    kind="Session"
    className="rs-session-card"
    labels={["Current goal","Delegating person"]}
  />
}

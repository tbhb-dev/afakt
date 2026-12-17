import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SessionCard.css'

export function SessionCard(props: ViewProps) {
  return <Card {...props}
    kind="Session"
    className="rs-session-card"
    labels={["Current goal","Delegating person"]}
  />
}

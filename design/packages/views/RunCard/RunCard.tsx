import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunCard.css'

export function RunCard(props: ViewProps) {
  return <Card {...props}
    kind="Run"
    className="rs-run-card"
    labels={["Stage","Agent"]}
  />
}

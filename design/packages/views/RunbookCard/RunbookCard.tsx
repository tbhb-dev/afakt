import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunbookCard.css'

export function RunbookCard(props: ViewProps) {
  return <Card {...props}
    kind="Runbook"
    className="rs-runbook-card"
    labels={["Entry condition","Maintainer"]}
  />
}

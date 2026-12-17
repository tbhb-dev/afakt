import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StatementCard.css'

export function StatementCard(props: ViewProps) {
  return <Card {...props}
    kind="Statement"
    className="rs-statement-card"
    labels={["Intent","Author"]}
  />
}

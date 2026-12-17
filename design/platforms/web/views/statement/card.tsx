import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function StatementCard(props: ViewProps) {
  return <Card {...props}
    kind="Statement"
    className="rs-statement-card"
    labels={["Intent","Author"]}
  />
}

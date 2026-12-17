import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function RunbookCard(props: ViewProps) {
  return <Card {...props}
    kind="Runbook"
    className="rs-runbook-card"
    labels={["Entry condition","Maintainer"]}
  />
}

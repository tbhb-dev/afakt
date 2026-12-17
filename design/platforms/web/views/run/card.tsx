import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function RunCard(props: ViewProps) {
  return <Card {...props}
    kind="Run"
    className="rs-run-card"
    labels={["Stage","Agent"]}
  />
}

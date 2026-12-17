import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function StandardCard(props: ViewProps) {
  return <Card {...props}
    kind="Standard"
    className="rs-standard-card"
    labels={["Rule","Owner"]}
  />
}

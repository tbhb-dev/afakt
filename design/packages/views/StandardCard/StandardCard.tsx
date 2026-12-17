import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandardCard.css'

export function StandardCard(props: ViewProps) {
  return <Card {...props}
    kind="Standard"
    className="rs-standard-card"
    labels={["Rule","Owner"]}
  />
}

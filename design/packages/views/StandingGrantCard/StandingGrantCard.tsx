import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandingGrantCard.css'

export function StandingGrantCard(props: ViewProps) {
  return <Card {...props}
    kind="Standing grant"
    className="rs-standing-grant-card"
    labels={["Permitted act","Issuer"]}
  />
}

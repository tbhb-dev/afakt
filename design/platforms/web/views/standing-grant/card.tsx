import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function StandingGrantCard(props: ViewProps) {
  return <Card {...props}
    kind="Standing grant"
    className="rs-standing-grant-card"
    labels={["Permitted act","Issuer"]}
  />
}

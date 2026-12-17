import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function ServiceLevelObjectiveCard(props: ViewProps) {
  return <Card {...props}
    kind="Service level objective"
    className="rs-service-level-objective-card"
    labels={["Target","Service owner"]}
  />
}

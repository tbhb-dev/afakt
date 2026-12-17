import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './ServiceLevelObjectiveCard.css'

export function ServiceLevelObjectiveCard(props: ViewProps) {
  return <Card {...props}
    kind="Service level objective"
    className="rs-service-level-objective-card"
    labels={["Target","Service owner"]}
  />
}

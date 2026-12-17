import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './ServiceLevelObjectiveCitation.css'

export function ServiceLevelObjectiveCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Service level objective"
    className="rs-service-level-objective-citation"
    labels={["Evaluation time"]}
  />
}

import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './ServiceLevelObjectiveDetail.css'

export function ServiceLevelObjectiveDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Service level objective"
    className="rs-service-level-objective-detail"
    labels={["Target","Service owner","Window","Evaluation time"]}
    action="Revise target" role="service owner"
  />
}

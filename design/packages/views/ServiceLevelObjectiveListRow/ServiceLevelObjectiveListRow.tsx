import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './ServiceLevelObjectiveListRow.css'

export function ServiceLevelObjectiveListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Service level objective"
    className="rs-service-level-objective-list-row"
    labels={["Indicator","Target","Window","Evaluation time"]}
  />
}

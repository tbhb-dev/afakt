import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function ServiceLevelObjectiveListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Service level objective"
    className="rs-service-level-objective-list-row"
    labels={["Indicator","Target","Window","Evaluation time"]}
  />
}

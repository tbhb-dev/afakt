import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './WorkflowListRow.css'

export function WorkflowListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Workflow"
    className="rs-workflow-list-row"
    labels={["Name","Current stage","Task queue","Definition version"]}
  />
}

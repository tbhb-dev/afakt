import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function WorkflowListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Workflow"
    className="rs-workflow-list-row"
    labels={["Name","Current stage","Task queue","Definition version"]}
  />
}

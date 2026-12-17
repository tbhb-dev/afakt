import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './TaskListRow.css'

export function TaskListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Task"
    className="rs-task-list-row"
    labels={["Title","Work slice","Completion test","Parent revision"]}
  />
}

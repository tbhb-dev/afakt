import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function TaskListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Task"
    className="rs-task-list-row"
    labels={["Title","Work slice","Completion test","Parent revision"]}
  />
}

import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './TaskDetail.css'

export function TaskDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Task"
    className="rs-task-detail"
    labels={["Work slice","Assignee","Completion test","Parent revision"]}
    action="Start work" role="assignee or delegated agent"
  />
}

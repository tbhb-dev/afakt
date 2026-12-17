import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './TaskCard.css'

export function TaskCard(props: ViewProps) {
  return <Card {...props}
    kind="Task"
    className="rs-task-card"
    labels={["Work slice","Assignee"]}
  />
}

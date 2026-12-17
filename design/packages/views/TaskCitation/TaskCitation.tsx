import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './TaskCitation.css'

export function TaskCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Task"
    className="rs-task-citation"
    labels={["Parent revision"]}
  />
}
